package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/logistics/application"
	"strings"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/logistics/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const shipmentColumns = `id, shipment_no::text, sub_order_id, order_id, user_id, shop_id,
provider, provider_shipment_no::text, tracking_no, carrier, status::text, item_summary,
receiver_name, receiver_phone, receiver_address, origin_city, destination_city,
current_location, shipped_at, delivered_at, created_at, updated_at`

const summaryColumns = `id, shipment_no::text, sub_order_id, order_id, status::text,
carrier, tracking_no, item_summary, receiver_name, receiver_phone,
current_location, shipped_at, delivered_at, created_at, updated_at`

type ShipmentRepository struct {
	pool *pgxpool.Pool
}

func NewShipmentRepository(pool *pgxpool.Pool) *ShipmentRepository {
	return &ShipmentRepository{pool: pool}
}

func (r *ShipmentRepository) GetBySubOrder(
	ctx context.Context,
	shopID int,
	subOrderID int,
) (*domain.Shipment, bool, error) {
	db := database.Conn(ctx, r.pool)
	const query = `SELECT ` + shipmentColumns + `
FROM shipments
WHERE shop_id = $1 AND sub_order_id = $2`

	shipment, err := scanShipment(db.QueryRow(ctx, query, shopID, subOrderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("repository.GetShipmentBySubOrder: %w", err)
	}
	events, err := loadEvents(ctx, db, shipment.ID)
	if err != nil {
		return nil, false, fmt.Errorf("repository.GetShipmentBySubOrder: %w", err)
	}
	shipment.Events = events
	return shipment, true, nil
}

func (r *ShipmentRepository) Create(
	ctx context.Context,
	shipment *domain.Shipment,
) (*domain.Shipment, bool, error) {
	db := database.Conn(ctx, r.pool)
	const query = `INSERT INTO shipments
    (shipment_no, sub_order_id, order_id, user_id, shop_id, provider,
     provider_shipment_no, tracking_no, carrier, status, item_summary,
     receiver_name, receiver_phone, receiver_address, origin_city,
     destination_city, current_location, shipped_at, delivered_at)
VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid, $8, $9,
        $10::shipment_status, $11, $12, $13, $14, $15, $16, $17, $18, $19)
ON CONFLICT DO NOTHING
RETURNING ` + shipmentColumns

	inserted, err := scanShipment(db.QueryRow(
		ctx,
		query,
		shipment.ShipmentNo,
		shipment.SubOrderID,
		shipment.OrderID,
		shipment.UserID,
		shipment.ShopID,
		shipment.Provider,
		shipment.ProviderShipmentNo,
		shipment.ProviderTrackingNo,
		shipment.Carrier,
		shipment.Status,
		shipment.ItemSummary,
		shipment.ReceiverName,
		shipment.ReceiverPhone,
		shipment.ReceiverAddress,
		shipment.OriginCity,
		shipment.DestinationCity,
		shipment.CurrentLocation,
		shipment.ShippedAt,
		shipment.DeliveredAt,
	))
	if err == nil {
		for _, event := range shipment.Events {
			if err := insertShipmentEvent(ctx, db, inserted.ID, event); err != nil {
				return nil, false, err
			}
		}
		inserted.Events, err = loadEvents(ctx, db, inserted.ID)
		if err != nil {
			return nil, false, err
		}
		return inserted, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, false, fmt.Errorf("insert shipment: %w", err)
	}

	existing, err := getShipmentBySubOrder(ctx, db, shipment.ShopID, shipment.SubOrderID)
	if err != nil {
		return nil, false, err
	}
	events, err := loadEvents(ctx, db, existing.ID)
	if err != nil {
		return nil, false, err
	}
	existing.Events = events
	return existing, false, nil
}

func (r *ShipmentRepository) GetForMerchant(
	ctx context.Context,
	shopID int,
	shipmentNo string,
) (*domain.Shipment, error) {
	shipment, err := getShipment(ctx, r.pool, shopID, 0, shipmentNo, false)
	if err != nil {
		return nil, fmt.Errorf("repository.GetShipmentForMerchant: %w", err)
	}
	events, err := loadEvents(ctx, r.pool, shipment.ID)
	if err != nil {
		return nil, fmt.Errorf("repository.GetShipmentForMerchant: %w", err)
	}
	shipment.Events = events
	return shipment, nil
}

func (r *ShipmentRepository) ListForMerchant(
	ctx context.Context,
	shopID int,
	filter application.ListFilter,
) (*application.ListResult, error) {
	where, args := shipmentFilter(shopID, 0, filter)

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM shipments `+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("repository.ListShipmentsForMerchant: count: %w", err)
	}

	limitIndex := len(args) + 1
	offsetIndex := len(args) + 2
	query := fmt.Sprintf(`SELECT `+summaryColumns+`
FROM shipments
%s
ORDER BY created_at DESC, id DESC
LIMIT $%d OFFSET $%d`, where, limitIndex, offsetIndex)
	listArgs := append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)

	rows, err := r.pool.Query(ctx, query, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("repository.ListShipmentsForMerchant: %w", err)
	}
	defer rows.Close()

	shipments := make([]application.Summary, 0)
	for rows.Next() {
		summary, err := scanSummary(rows)
		if err != nil {
			return nil, fmt.Errorf("repository.ListShipmentsForMerchant: %w", err)
		}
		shipments = append(shipments, *summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repository.ListShipmentsForMerchant: %w", err)
	}
	return &application.ListResult{
		Shipments: shipments,
		Page:      filter.Page,
		PageSize:  filter.PageSize,
		Total:     total,
	}, nil
}

func (r *ShipmentRepository) GetForBuyer(
	ctx context.Context,
	userID int,
	shipmentNo string,
) (*domain.Shipment, error) {
	shipment, err := getShipment(ctx, r.pool, 0, userID, shipmentNo, false)
	if err != nil {
		return nil, fmt.Errorf("repository.GetShipmentForBuyer: %w", err)
	}
	events, err := loadEvents(ctx, r.pool, shipment.ID)
	if err != nil {
		return nil, fmt.Errorf("repository.GetShipmentForBuyer: %w", err)
	}
	shipment.Events = events
	return shipment, nil
}

func (r *ShipmentRepository) ListForBuyerOrder(
	ctx context.Context,
	userID int,
	orderID int,
) ([]application.Summary, error) {
	const query = `SELECT ` + summaryColumns + `
FROM shipments
WHERE user_id = $1 AND order_id = $2
ORDER BY created_at, id`

	rows, err := r.pool.Query(ctx, query, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("repository.ListShipmentsForBuyerOrder: %w", err)
	}
	defer rows.Close()

	shipments := make([]application.Summary, 0)
	for rows.Next() {
		summary, err := scanSummary(rows)
		if err != nil {
			return nil, fmt.Errorf("repository.ListShipmentsForBuyerOrder: %w", err)
		}
		shipments = append(shipments, *summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("repository.ListShipmentsForBuyerOrder: %w", err)
	}
	return shipments, nil
}

func (r *ShipmentRepository) GetByShipmentNo(
	ctx context.Context,
	shipmentNo string,
) (*domain.Shipment, error) {
	db := database.Conn(ctx, r.pool)
	shipment, err := getShipment(ctx, db, 0, 0, shipmentNo, false)
	if err != nil {
		return nil, err
	}
	events, err := loadEvents(ctx, db, shipment.ID)
	if err != nil {
		return nil, err
	}
	shipment.Events = events
	return shipment, nil
}

func (r *ShipmentRepository) LockByShipmentNo(
	ctx context.Context,
	shipmentNo string,
) (*domain.Shipment, error) {
	return getShipment(ctx, database.Conn(ctx, r.pool), 0, 0, shipmentNo, true)
}

func (r *ShipmentRepository) FindEventShipment(
	ctx context.Context,
	eventID string,
) (int64, bool, error) {
	var shipmentID int64
	err := database.Conn(ctx, r.pool).QueryRow(
		ctx,
		`SELECT shipment_id FROM shipment_events WHERE event_id = $1::uuid`,
		eventID,
	).Scan(&shipmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find shipment event: %w", err)
	}
	return shipmentID, true, nil
}

func (r *ShipmentRepository) ApplyEvent(
	ctx context.Context,
	shipment *domain.Shipment,
	callback domain.Callback,
) (*domain.Shipment, error) {
	db := database.Conn(ctx, r.pool)
	tag, err := db.Exec(ctx, `UPDATE shipments
SET tracking_no = $2,
    status = $3::shipment_status,
    current_location = $4,
    delivered_at = $5,
    updated_at = $6
WHERE id = $1`, shipment.ID, shipment.ProviderTrackingNo, shipment.Status,
		shipment.CurrentLocation, shipment.DeliveredAt, shipment.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("update shipment from callback: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil, domain.ErrShipmentConflict
	}

	if err := insertShipmentEvent(ctx, db, shipment.ID, domain.Event{
		EventID:     callback.EventID,
		Sequence:    callback.Sequence,
		Status:      callback.Status,
		EventType:   callback.EventType,
		Description: callback.Description,
		Location:    callback.Location,
		OccurredAt:  callback.OccurredAt,
	}); err != nil {
		return nil, err
	}

	events, err := loadEvents(ctx, db, shipment.ID)
	if err != nil {
		return nil, err
	}
	shipment.Events = events
	return shipment, nil
}

func (repository *ShipmentRepository) ClaimShipmentForReconciliation(ctx context.Context) (*application.ShipmentReconciliationTarget, error) {
	const query = `WITH due AS (
    SELECT id FROM shipments
    WHERE reconciliation_next_at <= now()
    ORDER BY reconciliation_next_at, id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE shipments SET reconciliation_next_at = now() + make_interval(secs => $1)
FROM due WHERE shipments.id = due.id
RETURNING shipment_no::text, provider_shipment_no::text`
	var target application.ShipmentReconciliationTarget
	err := repository.pool.QueryRow(ctx, query, int(time.Minute.Seconds())).Scan(&target.ShipmentNo, &target.ProviderShipmentNo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim shipment for reconciliation: %w", err)
	}
	return &target, nil
}

func (repository *ShipmentRepository) FinishShipmentReconciliation(ctx context.Context, shipmentNo string) error {
	const query = `UPDATE shipments SET reconciliation_next_at = NULL
WHERE shipment_no = $1::uuid AND status = 'delivered'`
	if _, err := repository.pool.Exec(ctx, query, shipmentNo); err != nil {
		return fmt.Errorf("finish shipment reconciliation: %w", err)
	}
	return nil
}

func insertShipmentEvent(ctx context.Context, db database.DBTX, shipmentID int64, event domain.Event) error {
	const query = `INSERT INTO shipment_events
    (shipment_id, event_id, sequence, status, event_type, description, location, occurred_at)
VALUES ($1, $2::uuid, $3, $4::shipment_status, $5, $6, $7, $8)
ON CONFLICT (shipment_id, sequence) DO NOTHING`
	tag, err := db.Exec(ctx, query, shipmentID, event.EventID, event.Sequence,
		event.Status, event.EventType, event.Description, event.Location, event.OccurredAt)
	if err != nil {
		return fmt.Errorf("insert shipment event: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrShipmentConflict
	}
	return nil
}

func getShipment(
	ctx context.Context,
	db database.DBTX,
	shopID int,
	userID int,
	shipmentNo string,
	forUpdate bool,
) (*domain.Shipment, error) {
	conditions := []string{"shipment_no = $1::uuid"}
	args := []any{shipmentNo}
	if shopID > 0 {
		args = append(args, shopID)
		conditions = append(conditions, fmt.Sprintf("shop_id = $%d", len(args)))
	}
	if userID > 0 {
		args = append(args, userID)
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", len(args)))
	}

	query := `SELECT ` + shipmentColumns + ` FROM shipments WHERE ` + strings.Join(conditions, " AND ")
	if forUpdate {
		query += ` FOR UPDATE`
	}

	shipment, err := scanShipment(db.QueryRow(ctx, query, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrShipmentNotFound
	}
	if err != nil {
		return nil, err
	}
	return shipment, nil
}

func getShipmentBySubOrder(
	ctx context.Context,
	db database.DBTX,
	shopID int,
	subOrderID int,
) (*domain.Shipment, error) {
	const query = `SELECT ` + shipmentColumns + `
FROM shipments
WHERE shop_id = $1 AND sub_order_id = $2`

	shipment, err := scanShipment(db.QueryRow(ctx, query, shopID, subOrderID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrShipmentNotFound
	}
	if err != nil {
		return nil, err
	}
	return shipment, nil
}

func loadEvents(ctx context.Context, db database.DBTX, shipmentID int64) ([]domain.Event, error) {
	const query = `SELECT id, shipment_id, event_id::text, sequence, status::text,
event_type, description, location, occurred_at, created_at
FROM shipment_events
WHERE shipment_id = $1
ORDER BY sequence`

	rows, err := db.Query(ctx, query, shipmentID)
	if err != nil {
		return nil, fmt.Errorf("list shipment events: %w", err)
	}
	defer rows.Close()

	events := make([]domain.Event, 0)
	for rows.Next() {
		var event domain.Event
		var status string
		if err := rows.Scan(
			&event.ID,
			&event.ShipmentID,
			&event.EventID,
			&event.Sequence,
			&status,
			&event.EventType,
			&event.Description,
			&event.Location,
			&event.OccurredAt,
			&event.CreatedAt,
		); err != nil {
			return nil, err
		}
		event.Status = domain.Status(status)
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func shipmentFilter(shopID int, userID int, filter application.ListFilter) (string, []any) {
	conditions := []string{"shop_id = $1"}
	args := []any{shopID}
	if userID > 0 {
		conditions[0] = "user_id = $1"
		args[0] = userID
	}
	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf("status = $%d::shipment_status", len(args)))
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanShipment(row rowScanner) (*domain.Shipment, error) {
	var shipment domain.Shipment
	var status string
	if err := row.Scan(
		&shipment.ID,
		&shipment.ShipmentNo,
		&shipment.SubOrderID,
		&shipment.OrderID,
		&shipment.UserID,
		&shipment.ShopID,
		&shipment.Provider,
		&shipment.ProviderShipmentNo,
		&shipment.ProviderTrackingNo,
		&shipment.Carrier,
		&status,
		&shipment.ItemSummary,
		&shipment.ReceiverName,
		&shipment.ReceiverPhone,
		&shipment.ReceiverAddress,
		&shipment.OriginCity,
		&shipment.DestinationCity,
		&shipment.CurrentLocation,
		&shipment.ShippedAt,
		&shipment.DeliveredAt,
		&shipment.CreatedAt,
		&shipment.UpdatedAt,
	); err != nil {
		return nil, err
	}
	shipment.Status = domain.Status(status)
	return &shipment, nil
}

func scanSummary(row rowScanner) (*application.Summary, error) {
	var summary application.Summary
	var status string
	if err := row.Scan(
		&summary.ID,
		&summary.ShipmentNo,
		&summary.SubOrderID,
		&summary.OrderID,
		&status,
		&summary.Carrier,
		&summary.ProviderTrackingNo,
		&summary.ItemSummary,
		&summary.ReceiverName,
		&summary.ReceiverPhone,
		&summary.CurrentLocation,
		&summary.ShippedAt,
		&summary.DeliveredAt,
		&summary.CreatedAt,
		&summary.UpdatedAt,
	); err != nil {
		return nil, err
	}
	summary.Status = domain.Status(status)
	return &summary, nil
}
