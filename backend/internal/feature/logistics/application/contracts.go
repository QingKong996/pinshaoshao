package application

import (
	"time"

	"pinshaoshao/internal/feature/logistics/domain"
)

type ProviderShipmentRequest struct {
	MerchantOrderNo string
	ItemSummary     string
	Carrier         string
	ReceiverName    string
	ReceiverPhone   string
	ReceiverAddress string
	NotifyURL       string
}

type Dispatch struct {
	SubOrderID int
	ShopID     int
	Request    ProviderShipmentRequest
	Attempts   int
	RetryBase  int
}

type ProviderShipmentResult struct {
	ShipmentNo      string
	MerchantNo      string
	TrackingNo      string
	Carrier         string
	Status          domain.Status
	OriginCity      string
	DestinationCity string
	CurrentLocation string
	DispatchedAt    *time.Time
	DeliveredAt     *time.Time
	Events          []domain.Event
}

type ShipmentReconciliationTarget struct {
	ShipmentNo         string
	ProviderShipmentNo string
}

type ListFilter struct {
	Status   domain.Status
	Page     int
	PageSize int
}

type Summary struct {
	ID                 int64
	ShipmentNo         string
	SubOrderID         int
	OrderID            int
	Status             domain.Status
	Carrier            string
	ProviderTrackingNo string
	ItemSummary        string
	ReceiverName       string
	ReceiverPhone      string
	CurrentLocation    string
	ShippedAt          time.Time
	DeliveredAt        *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type ListResult struct {
	Shipments []Summary
	Page      int
	PageSize  int
	Total     int64
}
