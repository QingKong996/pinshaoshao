package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"pinshaoshao/internal/feature/logistics/domain"

	"pinshaoshao/internal/feature/order/application/shippingport"
	"pinshaoshao/internal/transaction"

	"github.com/google/uuid"
)

const (
	providerMockLogistics = "mocklogistics"
	maxCarrierLength      = 64
	defaultPage           = 1
	defaultPageSize       = 10
	maxPage               = 1_000_000
	maxPageSize           = 100
)

var shipmentNamespace = uuid.MustParse("6f1b9b76-6f19-4f2b-9816-94c1e7d0063d")

type ShipmentRepository interface {
	GetBySubOrder(ctx context.Context, shopID int, subOrderID int) (*domain.Shipment, bool, error)
	SaveDispatch(ctx context.Context, dispatch Dispatch) (Dispatch, error)
	ClaimDueDispatch(ctx context.Context) (*Dispatch, error)
	DeleteDispatch(ctx context.Context, subOrderID int) error
	RecordDispatchFailure(ctx context.Context, dispatch Dispatch, cause string, stop bool) (bool, error)
	ClaimShipmentForReconciliation(ctx context.Context) (*ShipmentReconciliationTarget, error)
	FinishShipmentReconciliation(ctx context.Context, shipmentNo string) error
	Create(ctx context.Context, shipment *domain.Shipment) (*domain.Shipment, bool, error)
	GetForMerchant(ctx context.Context, shopID int, shipmentNo string) (*domain.Shipment, error)
	ListForMerchant(ctx context.Context, shopID int, filter ListFilter) (*ListResult, error)
	GetForBuyer(ctx context.Context, userID int, shipmentNo string) (*domain.Shipment, error)
	ListForBuyerOrder(ctx context.Context, userID int, orderID int) ([]Summary, error)
	GetByShipmentNo(ctx context.Context, shipmentNo string) (*domain.Shipment, error)
	LockByShipmentNo(ctx context.Context, shipmentNo string) (*domain.Shipment, error)
	FindEventShipment(ctx context.Context, eventID string) (int64, bool, error)
	ApplyEvent(
		ctx context.Context,
		shipment *domain.Shipment,
		callback domain.Callback,
	) (*domain.Shipment, error)
}

type ShippingGateway interface {
	Dispatch(ctx context.Context, input ProviderShipmentRequest) (*ProviderShipmentResult, error)
	GetShipment(ctx context.Context, shipmentNo string) (*ProviderShipmentResult, error)
}

type Config struct {
	NotifyURL string
	Gateway   ShippingGateway
}

type ShipmentService struct {
	repository ShipmentRepository
	orders     shippingport.Lifecycle
	transactor transaction.Runner
	gateway    ShippingGateway
	notifyURL  string
}

func NewShipmentService(
	repository ShipmentRepository,
	orders shippingport.Lifecycle,
	transactor transaction.Runner,
	config Config,
) *ShipmentService {
	return &ShipmentService{
		repository: repository,
		orders:     orders,
		transactor: transactor,
		gateway:    config.Gateway,
		notifyURL:  strings.TrimSpace(config.NotifyURL),
	}
}

func (s *ShipmentService) Ship(
	ctx context.Context,
	shopID int,
	subOrderID int,
	carrier string,
) (*domain.Shipment, bool, error) {
	if shopID <= 0 || subOrderID <= 0 {
		return nil, false, domain.ErrInvalidSubOrderID
	}
	carrier = strings.TrimSpace(carrier)
	if utf8.RuneCountInString(carrier) > maxCarrierLength {
		return nil, false, domain.ErrInvalidShipmentInput
	}

	existing, found, err := s.repository.GetBySubOrder(ctx, shopID, subOrderID)
	if err != nil {
		return nil, false, fmt.Errorf("service.Ship: %w", err)
	}
	if found {
		return existing, false, nil
	}

	target, err := s.orders.GetShipmentTarget(ctx, shopID, subOrderID)
	if err != nil {
		return nil, false, fmt.Errorf("service.Ship: %w", mapOrderError(err))
	}
	switch target.Status {
	case "awaiting_shipment":
	case "shipped", "completed":
		existing, found, err := s.repository.GetBySubOrder(ctx, shopID, subOrderID)
		if err != nil {
			return nil, false, fmt.Errorf("service.Ship: %w", err)
		}
		if found {
			return existing, false, nil
		}
		return nil, false, domain.ErrShipmentConflict
	default:
		return nil, false, domain.ErrOrderNotShippable
	}

	shipmentNo := uuid.NewSHA1(shipmentNamespace, []byte(fmt.Sprintf("sub-order:%d", subOrderID)))
	dispatch, err := s.repository.SaveDispatch(ctx, Dispatch{
		SubOrderID: target.SubOrderID,
		ShopID:     target.ShopID,
		Request: ProviderShipmentRequest{
			MerchantOrderNo: shipmentNo.String(),
			ItemSummary:     target.ItemSummary,
			Carrier:         carrier,
			ReceiverName:    target.ReceiverName,
			ReceiverPhone:   target.ReceiverPhone,
			ReceiverAddress: target.ShippingAddress,
			NotifyURL:       s.notifyURL,
		},
	})
	if err != nil {
		return nil, false, fmt.Errorf("service.Ship: %w", err)
	}
	shipment, created, err := s.dispatch(ctx, dispatch)
	if err != nil {
		s.recordDispatchFailure(ctx, dispatch, err)
		return nil, false, fmt.Errorf("service.Ship: %w", err)
	}
	return shipment, created, nil
}

func (s *ShipmentService) dispatch(ctx context.Context, dispatch Dispatch) (*domain.Shipment, bool, error) {
	existing, found, err := s.repository.GetBySubOrder(ctx, dispatch.ShopID, dispatch.SubOrderID)
	if err != nil {
		return nil, false, err
	}
	if found {
		return existing, false, s.repository.DeleteDispatch(ctx, dispatch.SubOrderID)
	}
	result, err := s.gateway.Dispatch(ctx, dispatch.Request)
	if err != nil {
		return nil, false, err
	}
	if err := validateProviderResult(dispatch.Request.MerchantOrderNo, result); err != nil {
		return nil, false, err
	}

	shippedAt := time.Now().UTC()
	if result.DispatchedAt != nil {
		shippedAt = result.DispatchedAt.UTC()
	}
	shipment := &domain.Shipment{
		ShipmentNo:         dispatch.Request.MerchantOrderNo,
		SubOrderID:         dispatch.SubOrderID,
		ShopID:             dispatch.ShopID,
		Provider:           providerMockLogistics,
		ProviderShipmentNo: result.ShipmentNo,
		ProviderTrackingNo: result.TrackingNo,
		Carrier:            result.Carrier,
		Status:             result.Status,
		ItemSummary:        dispatch.Request.ItemSummary,
		ReceiverName:       dispatch.Request.ReceiverName,
		ReceiverPhone:      dispatch.Request.ReceiverPhone,
		ReceiverAddress:    dispatch.Request.ReceiverAddress,
		OriginCity:         result.OriginCity,
		DestinationCity:    result.DestinationCity,
		CurrentLocation:    result.CurrentLocation,
		ShippedAt:          shippedAt,
		Events:             result.Events,
	}
	if result.DeliveredAt != nil {
		deliveredAt := result.DeliveredAt.UTC()
		shipment.DeliveredAt = &deliveredAt
	}

	var (
		stored  *domain.Shipment
		created bool
	)
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		lockedTarget, transitioned, err := s.orders.ShipSubOrder(
			ctx,
			dispatch.ShopID,
			dispatch.SubOrderID,
			shipment.ShippedAt,
		)
		if err != nil {
			return mapOrderError(err)
		}
		shipment.UserID = lockedTarget.UserID
		shipment.OrderID = lockedTarget.OrderID
		if !transitioned {
			existing, found, err := s.repository.GetBySubOrder(
				ctx,
				dispatch.ShopID,
				dispatch.SubOrderID,
			)
			if err != nil {
				return err
			}
			if !found {
				return domain.ErrShipmentConflict
			}
			stored = existing
			return s.repository.DeleteDispatch(ctx, dispatch.SubOrderID)
		}
		stored, created, err = s.repository.Create(ctx, shipment)
		if err != nil {
			return err
		}
		if stored.DeliveredAt != nil {
			if err := s.orders.CompleteSubOrder(ctx, stored.SubOrderID, *stored.DeliveredAt); err != nil {
				return mapOrderError(err)
			}
		}
		return s.repository.DeleteDispatch(ctx, dispatch.SubOrderID)
	})
	if err != nil {
		return nil, false, err
	}
	return stored, created, nil
}

func (s *ShipmentService) GetForMerchant(
	ctx context.Context,
	shopID int,
	shipmentNo string,
) (*domain.Shipment, error) {
	if shopID <= 0 {
		return nil, domain.ErrShipmentNotFound
	}
	normalized, err := normalizeShipmentNo(shipmentNo)
	if err != nil {
		return nil, err
	}
	shipment, err := s.repository.GetForMerchant(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.GetForMerchant: %w", err)
	}
	return shipment, nil
}

func (s *ShipmentService) ListForMerchant(
	ctx context.Context,
	shopID int,
	filter ListFilter,
) (*ListResult, error) {
	normalized, err := normalizeListFilter(filter)
	if err != nil {
		return nil, err
	}
	if shopID <= 0 {
		return nil, domain.ErrShipmentNotFound
	}
	result, err := s.repository.ListForMerchant(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListForMerchant: %w", err)
	}
	return result, nil
}

func (s *ShipmentService) GetForBuyer(
	ctx context.Context,
	userID int,
	shipmentNo string,
) (*domain.Shipment, error) {
	if userID <= 0 {
		return nil, domain.ErrShipmentNotFound
	}
	normalized, err := normalizeShipmentNo(shipmentNo)
	if err != nil {
		return nil, err
	}
	shipment, err := s.repository.GetForBuyer(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.GetForBuyer: %w", err)
	}
	return shipment, nil
}

func (s *ShipmentService) ListForBuyerOrder(
	ctx context.Context,
	userID int,
	orderID int,
) ([]Summary, error) {
	if userID <= 0 || orderID <= 0 {
		return nil, domain.ErrInvalidShipmentList
	}
	shipments, err := s.repository.ListForBuyerOrder(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.ListForBuyerOrder: %w", err)
	}
	return shipments, nil
}

func (s *ShipmentService) HandleCallback(
	ctx context.Context,
	callback domain.Callback,
) (*domain.Shipment, error) {
	eventID, err := uuid.Parse(strings.TrimSpace(callback.EventID))
	if err != nil || eventID == uuid.Nil {
		return nil, fmt.Errorf("service.HandleCallback: %w", domain.ErrInvalidCallback)
	}
	shipmentNo, err := uuid.Parse(strings.TrimSpace(callback.ShipmentNo))
	if err != nil || shipmentNo == uuid.Nil {
		return nil, fmt.Errorf("service.HandleCallback: %w", domain.ErrInvalidCallback)
	}
	providerShipmentNo, err := uuid.Parse(strings.TrimSpace(callback.ProviderShipmentNo))
	if err != nil || providerShipmentNo == uuid.Nil {
		return nil, fmt.Errorf("service.HandleCallback: %w", domain.ErrInvalidCallback)
	}
	callback.EventType = strings.TrimSpace(callback.EventType)
	if !domain.ValidEventType(callback.EventType) ||
		!callback.Status.Valid() ||
		domain.EventTypeForStatus(callback.Status) != callback.EventType ||
		callback.Sequence <= 0 ||
		callback.OccurredAt.IsZero() ||
		strings.TrimSpace(callback.Description) == "" ||
		strings.TrimSpace(callback.Location) == "" {
		return nil, fmt.Errorf("service.HandleCallback: %w", domain.ErrInvalidCallback)
	}

	callback.EventID = eventID.String()
	callback.ShipmentNo = shipmentNo.String()
	callback.ProviderShipmentNo = providerShipmentNo.String()
	callback.EventType = strings.TrimSpace(callback.EventType)
	callback.ProviderTrackingNo = strings.TrimSpace(callback.ProviderTrackingNo)
	callback.Description = strings.TrimSpace(callback.Description)
	callback.Location = strings.TrimSpace(callback.Location)
	callback.OccurredAt = callback.OccurredAt.UTC()

	var result *domain.Shipment
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		identity, err := s.repository.GetByShipmentNo(ctx, callback.ShipmentNo)
		if err != nil {
			return err
		}
		if identity.ProviderShipmentNo != callback.ProviderShipmentNo {
			return domain.ErrShipmentConflict
		}
		if err := s.orders.LockOrder(ctx, identity.OrderID); err != nil {
			return mapOrderError(err)
		}

		shipment, err := s.repository.LockByShipmentNo(ctx, callback.ShipmentNo)
		if err != nil {
			return err
		}
		if shipment.ProviderShipmentNo != callback.ProviderShipmentNo {
			return domain.ErrShipmentConflict
		}

		existingShipmentID, found, err := s.repository.FindEventShipment(
			ctx,
			callback.EventID,
		)
		if err != nil {
			return err
		}
		if found {
			if existingShipmentID != shipment.ID {
				return domain.ErrShipmentConflict
			}
			result, err = s.repository.GetByShipmentNo(ctx, callback.ShipmentNo)
			return err
		}

		shipment.ApplyCallback(callback, time.Now())
		result, err = s.repository.ApplyEvent(ctx, shipment, callback)
		if err != nil {
			return err
		}
		if callback.Status.IsDelivered() {
			if err := s.orders.CompleteSubOrder(
				ctx,
				shipment.SubOrderID,
				callback.OccurredAt,
			); err != nil {
				return mapOrderError(err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("service.HandleCallback: %w", err)
	}
	return result, nil
}

func normalizeShipmentNo(value string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(value))
	if err != nil || parsed == uuid.Nil {
		return "", domain.ErrInvalidShipmentNo
	}
	return parsed.String(), nil
}

func normalizeListFilter(filter ListFilter) (ListFilter, error) {
	if filter.Page == 0 {
		filter.Page = defaultPage
	}
	if filter.PageSize == 0 {
		filter.PageSize = defaultPageSize
	}
	if filter.Page < 1 ||
		filter.Page > maxPage ||
		filter.PageSize < 1 ||
		filter.PageSize > maxPageSize {
		return ListFilter{}, domain.ErrInvalidShipmentList
	}
	if filter.Status != "" && !filter.Status.Valid() {
		return ListFilter{}, domain.ErrInvalidShipmentList
	}
	return filter, nil
}

func validateProviderResult(
	merchantNo string,
	result *ProviderShipmentResult,
) error {
	if result == nil {
		return domain.ErrProviderInvalid
	}
	providerNo, err := uuid.Parse(strings.TrimSpace(result.ShipmentNo))
	if err != nil ||
		providerNo == uuid.Nil ||
		result.MerchantNo != merchantNo ||
		strings.TrimSpace(result.TrackingNo) == "" ||
		strings.TrimSpace(result.Carrier) == "" ||
		!result.Status.Valid() ||
		result.Status.IsDelivered() != (result.DeliveredAt != nil) {
		return domain.ErrProviderInvalid
	}
	if result.DeliveredAt != nil && (result.DeliveredAt.IsZero() ||
		result.DispatchedAt == nil || result.DispatchedAt.IsZero() ||
		result.DeliveredAt.Before(*result.DispatchedAt)) {
		return domain.ErrProviderInvalid
	}
	result.ShipmentNo = providerNo.String()
	result.TrackingNo = strings.TrimSpace(result.TrackingNo)
	result.Carrier = strings.TrimSpace(result.Carrier)
	var previousSequence int
	for index := range result.Events {
		event := &result.Events[index]
		eventID, err := uuid.Parse(event.EventID)
		if err != nil || eventID == uuid.Nil ||
			event.Sequence <= previousSequence ||
			!event.Status.Valid() || event.Status.Rank() > result.Status.Rank() ||
			domain.EventTypeForStatus(event.Status) != event.EventType || event.OccurredAt.IsZero() ||
			strings.TrimSpace(event.Description) == "" || strings.TrimSpace(event.Location) == "" {
			return domain.ErrProviderInvalid
		}
		event.EventID = eventID.String()
		previousSequence = event.Sequence
	}
	if len(result.Events) > 0 {
		latest := result.Events[len(result.Events)-1]
		if latest.Status != result.Status || (result.DeliveredAt != nil && !latest.OccurredAt.Equal(*result.DeliveredAt)) {
			return domain.ErrProviderInvalid
		}
	}
	return nil
}

func mapOrderError(err error) error {
	switch {
	case errors.Is(err, shippingport.ErrSubOrderNotFound):
		return domain.ErrShipmentNotFound
	case errors.Is(err, shippingport.ErrSubOrderNotShippable):
		return domain.ErrOrderNotShippable
	default:
		return err
	}
}
