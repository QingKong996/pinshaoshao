package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"pinshaoshao/internal/feature/inventory/stockport"
	"pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/model"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/order/shippingport"
)

const maxShipmentItemSummaryLen = 200

func (s *OrderService) LockForPayment(
	ctx context.Context,
	userID int,
	orderID int,
) (*paymentport.Order, error) {
	target, err := s.orderRepository.LockPaymentTarget(ctx, userID, orderID)
	if err != nil {
		if errors.Is(err, apperr.ErrOrderNotFound) {
			return nil, paymentport.ErrOrderNotFound
		}
		return nil, fmt.Errorf("service.LockOrderForPayment: %w", err)
	}
	return &paymentport.Order{
		ID:               target.OrderID,
		UserID:           target.UserID,
		Status:           paymentport.OrderStatus(target.Status),
		TotalAmountCents: target.TotalAmountCents,
		ExpiresAt:        target.ExpiresAt(),
		Expired:          target.Expired(time.Now()),
	}, nil
}

func (s *OrderService) SettlePayment(
	ctx context.Context,
	orderID int,
	paidAt time.Time,
) (paymentport.OrderStatus, error) {
	target, err := s.orderRepository.LockSettlementTarget(ctx, orderID)
	if err != nil {
		return "", fmt.Errorf("service.SettleOrderPayment: %w", err)
	}
	if target.Status != model.OrderStatusPendingPayment {
		return paymentport.OrderStatus(target.Status), nil
	}
	if target.Expired(paidAt.UTC()) {
		return "", &paymentport.OrderExpiredError{OrderID: orderID}
	}
	if err := s.orderRepository.MarkPaid(ctx, orderID, paidAt); err != nil {
		return "", fmt.Errorf("service.SettleOrderPayment: %w", err)
	}
	if err := s.orderRepository.MarkSubOrdersAwaitingShipment(ctx, orderID); err != nil {
		return "", fmt.Errorf("service.SettleOrderPayment: %w", err)
	}
	return paymentport.OrderStatusPaid, nil
}

func (s *OrderService) GetShipmentTarget(
	ctx context.Context,
	shopID int,
	subOrderID int,
) (*shippingport.Target, error) {
	target, err := s.orderRepository.GetShippingTarget(ctx, shopID, subOrderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetShipmentTarget: %w", mapShippingError(err))
	}
	return shipmentTarget(target), nil
}

func (s *OrderService) LockOrder(
	ctx context.Context,
	orderID int,
) error {
	if err := s.orderRepository.LockOrder(ctx, orderID); err != nil {
		return fmt.Errorf("service.LockOrderForShipping: %w", mapShippingError(err))
	}
	return nil
}

func (s *OrderService) ShipSubOrder(
	ctx context.Context,
	shopID int,
	subOrderID int,
	shippedAt time.Time,
) (*shippingport.Target, bool, error) {
	target, err := s.orderRepository.LoadShippingTarget(ctx, shopID, subOrderID, false)
	if err != nil {
		return nil, false, fmt.Errorf("service.ShipSubOrder: %w", mapShippingError(err))
	}
	if err := s.orderRepository.LockOrder(ctx, target.OrderID); err != nil {
		return nil, false, fmt.Errorf("service.ShipSubOrder: %w", mapShippingError(err))
	}
	target, err = s.orderRepository.LoadShippingTarget(ctx, shopID, subOrderID, true)
	if err != nil {
		return nil, false, fmt.Errorf("service.ShipSubOrder: %w", mapShippingError(err))
	}

	switch target.Status {
	case model.SubOrderStatusShipped, model.SubOrderStatusCompleted:
		return shipmentTarget(target), false, nil
	case model.SubOrderStatusAwaitingShipment:
	default:
		return nil, false, shippingport.ErrSubOrderNotShippable
	}

	if len(target.Items) == 0 {
		return nil, false, apperr.ErrOrderStateInvalid
	}
	reservations := make([]stockport.ReservationItem, 0, len(target.Items))
	for _, item := range target.Items {
		reservations = append(reservations, stockport.ReservationItem{
			SKUID:    item.SKUID,
			Quantity: item.Quantity,
		})
	}
	if err := s.reservation.Commit(ctx, reservations); err != nil {
		if errors.Is(err, stockport.ErrReservationInvalid) ||
			errors.Is(err, stockport.ErrInventoryItemNotFound) {
			return nil, false, apperr.ErrOrderStateInvalid
		}
		return nil, false, fmt.Errorf("service.ShipSubOrder: %w", err)
	}
	if err := s.orderRepository.MarkSubOrderShipped(ctx, subOrderID, shippedAt); err != nil {
		return nil, false, fmt.Errorf("service.ShipSubOrder: %w", mapShippingError(err))
	}
	if err := s.recalculateOrderStatus(ctx, target.OrderID); err != nil {
		return nil, false, fmt.Errorf("service.ShipSubOrder: %w", err)
	}

	target.Status = model.SubOrderStatusShipped
	return shipmentTarget(target), true, nil
}

func (s *OrderService) CompleteSubOrder(
	ctx context.Context,
	subOrderID int,
	deliveredAt time.Time,
) error {
	target, err := s.orderRepository.LoadShippingTarget(ctx, 0, subOrderID, false)
	if err != nil {
		return fmt.Errorf("service.CompleteSubOrder: %w", mapShippingError(err))
	}
	if err := s.orderRepository.LockOrder(ctx, target.OrderID); err != nil {
		return fmt.Errorf("service.CompleteSubOrder: %w", mapShippingError(err))
	}
	target, err = s.orderRepository.LoadShippingTarget(ctx, 0, subOrderID, true)
	if err != nil {
		return fmt.Errorf("service.CompleteSubOrder: %w", mapShippingError(err))
	}

	switch target.Status {
	case model.SubOrderStatusCompleted:
		return nil
	case model.SubOrderStatusShipped:
	default:
		return shippingport.ErrSubOrderNotShippable
	}
	if err := s.orderRepository.MarkSubOrderCompleted(ctx, subOrderID, deliveredAt); err != nil {
		return fmt.Errorf("service.CompleteSubOrder: %w", mapShippingError(err))
	}
	if err := s.recalculateOrderStatus(ctx, target.OrderID); err != nil {
		return fmt.Errorf("service.CompleteSubOrder: %w", err)
	}
	return nil
}

func (s *OrderService) recalculateOrderStatus(
	ctx context.Context,
	orderID int,
) error {
	counts, err := s.orderRepository.LoadSubOrderStatusCounts(ctx, orderID)
	if err != nil {
		return err
	}
	status, err := counts.OrderStatus()
	if err != nil {
		return err
	}
	return s.orderRepository.SetOrderStatus(ctx, orderID, status)
}

func shipmentTarget(target *model.ShipmentTarget) *shippingport.Target {
	return &shippingport.Target{
		SubOrderID:      target.SubOrderID,
		OrderID:         target.OrderID,
		UserID:          target.UserID,
		ShopID:          target.ShopID,
		ShopName:        target.ShopName,
		Status:          string(target.Status),
		ItemSummary:     truncateSummary(shipmentItemSummary(target.Items), maxShipmentItemSummaryLen),
		ReceiverName:    target.ReceiverName,
		ReceiverPhone:   target.ReceiverPhone,
		ShippingAddress: target.ShippingAddress,
	}
}

func shipmentItemSummary(items []model.ShipmentItem) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("%s x%d", item.ProductName, item.Quantity))
	}
	return strings.Join(parts, ", ")
}

func truncateSummary(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return strings.TrimSpace(string(runes[:limit]))
}

func mapShippingError(err error) error {
	switch {
	case errors.Is(err, apperr.ErrOrderNotFound):
		return shippingport.ErrSubOrderNotFound
	case errors.Is(err, apperr.ErrOrderStateInvalid):
		return shippingport.ErrSubOrderNotShippable
	default:
		return err
	}
}

var (
	_ paymentport.Lifecycle  = (*OrderService)(nil)
	_ shippingport.Lifecycle = (*OrderService)(nil)
)
