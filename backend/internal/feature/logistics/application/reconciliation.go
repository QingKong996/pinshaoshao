package application

import (
	"context"
	"log/slog"

	"pinshaoshao/internal/feature/logistics/domain"
)

func (service *ShipmentService) ReconcileShipments(ctx context.Context, limit int) {
	for processed := 0; processed < limit && ctx.Err() == nil; processed++ {
		target, err := service.repository.ClaimShipmentForReconciliation(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "claim shipment reconciliation", "error", err)
			return
		}
		if target == nil {
			return
		}
		lookupCtx, cancel := context.WithTimeout(ctx, dispatchAttemptTimeout)
		err = service.reconcileShipment(lookupCtx, *target)
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "reconcile shipment", "shipment_no", target.ShipmentNo, "error", err)
		}
	}
}

func (service *ShipmentService) reconcileShipment(ctx context.Context, target ShipmentReconciliationTarget) error {
	result, err := service.gateway.GetShipment(ctx, target.ProviderShipmentNo)
	if err != nil {
		return err
	}
	if err := validateProviderResult(target.ShipmentNo, result); err != nil {
		return err
	}
	if result.ShipmentNo != target.ProviderShipmentNo || len(result.Events) == 0 {
		return domain.ErrProviderInvalid
	}
	for _, event := range result.Events {
		if _, err := service.HandleCallback(ctx, domain.Callback{
			EventID:            event.EventID,
			EventType:          event.EventType,
			ShipmentNo:         target.ShipmentNo,
			ProviderShipmentNo: target.ProviderShipmentNo,
			ProviderTrackingNo: result.TrackingNo,
			Status:             event.Status,
			Sequence:           event.Sequence,
			Description:        event.Description,
			Location:           event.Location,
			OccurredAt:         event.OccurredAt,
		}); err != nil {
			return err
		}
	}
	if result.Status.IsDelivered() {
		return service.repository.FinishShipmentReconciliation(ctx, target.ShipmentNo)
	}
	return nil
}
