package application

import (
	"context"
	"fmt"

	"pinshaoshao/internal/feature/order/domain"
)

func (s *OrderService) ListMerchant(ctx context.Context, shopID int, filter MerchantOrderListFilter) (*MerchantOrderListResult, error) {
	normalized, err := normalizeMerchantOrderListFilter(filter)
	if err != nil {
		return nil, fmt.Errorf("service.ListMerchantOrders: %w", err)
	}

	orders, err := s.orderRepository.ListMerchant(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListMerchantOrders: %w", err)
	}
	return orders, nil
}

func (s *OrderService) GetMerchant(ctx context.Context, shopID int, subOrderID int) (*MerchantOrderDetail, error) {
	if subOrderID <= 0 {
		return nil, fmt.Errorf("service.GetMerchantOrder: %w", domain.ErrInvalidOrderID)
	}

	order, err := s.orderRepository.GetMerchant(ctx, shopID, subOrderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetMerchantOrder: %w", err)
	}
	return order, nil
}

func (s *OrderService) GetMerchantReceiver(
	ctx context.Context,
	shopID int,
	subOrderID int,
) (*MerchantOrderReceiver, error) {
	if subOrderID <= 0 {
		return nil, fmt.Errorf("service.GetMerchantReceiver: %w", domain.ErrInvalidOrderID)
	}

	receiver, err := s.orderRepository.GetMerchantReceiver(ctx, shopID, subOrderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetMerchantReceiver: %w", err)
	}
	if !receiver.Status.AllowsReceiverDisclosure() {
		return nil, fmt.Errorf("service.GetMerchantReceiver: %w", domain.ErrReceiverUnavailable)
	}
	return receiver, nil
}

func normalizeMerchantOrderListFilter(filter MerchantOrderListFilter) (MerchantOrderListFilter, error) {
	normalized, err := normalizeOrderListFilter(OrderListFilter{
		Page:     filter.Page,
		PageSize: filter.PageSize,
	})
	if err != nil {
		return MerchantOrderListFilter{}, err
	}
	if filter.Status != "" && !validSubOrderStatus(filter.Status) {
		return MerchantOrderListFilter{}, domain.ErrInvalidOrderList
	}
	return MerchantOrderListFilter{
		Status:   filter.Status,
		Page:     normalized.Page,
		PageSize: normalized.PageSize,
	}, nil
}

func validSubOrderStatus(status domain.SubOrderStatus) bool {
	switch status {
	case domain.SubOrderStatusPendingPayment,
		domain.SubOrderStatusAwaitingShipment,
		domain.SubOrderStatusShipped,
		domain.SubOrderStatusCompleted,
		domain.SubOrderStatusCancelled:
		return true
	default:
		return false
	}
}
