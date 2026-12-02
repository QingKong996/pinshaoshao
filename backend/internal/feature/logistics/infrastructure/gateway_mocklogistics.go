package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"pinshaoshao/internal/feature/logistics/application"
	"strings"
	"time"

	"pinshaoshao/internal/feature/logistics/domain"

	"pinshaoshao/internal/http/sessionclient"
)

const (
	loginPath          = "/mocklogistics/api/v1/auth/login"
	createShipmentPath = "/mocklogistics/api/v1/shipments"
	maxResponseBytes   = 64 << 10
)

type mockLogisticsClient struct {
	baseURL *url.URL
	session *sessionclient.Client
}

func NewMockLogisticsClient(
	baseURL string,
	username string,
	password string,
	httpClient *http.Client,
) (*mockLogisticsClient, error) {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" {
		return nil, fmt.Errorf("invalid mock logistics gateway URL")
	}
	session, err := sessionclient.New(
		parsed.String(),
		loginPath,
		username,
		password,
		httpClient,
	)
	if err != nil {
		return nil, fmt.Errorf("create mock logistics session: %w", err)
	}
	return &mockLogisticsClient{baseURL: parsed, session: session}, nil
}

type createShipmentRequest struct {
	MerchantOrderNo string `json:"merchant_order_no"`
	ItemSummary     string `json:"item_summary,omitempty"`
	Carrier         string `json:"carrier,omitempty"`
	ReceiverName    string `json:"receiver_name,omitempty"`
	ReceiverPhone   string `json:"receiver_phone,omitempty"`
	ReceiverAddress string `json:"receiver_address,omitempty"`
	NotifyURL       string `json:"notify_url"`
}

type shipmentResponse struct {
	ShipmentNo      string     `json:"shipment_no"`
	MerchantOrderNo string     `json:"merchant_order_no"`
	TrackingNo      string     `json:"tracking_no"`
	Carrier         string     `json:"carrier"`
	Status          string     `json:"status"`
	OriginCity      string     `json:"origin_city"`
	DestinationCity string     `json:"destination_city"`
	CurrentLocation string     `json:"current_location"`
	DispatchedAt    *time.Time `json:"dispatched_at"`
	DeliveredAt     *time.Time `json:"delivered_at"`
	Events          []struct {
		EventID     string        `json:"event_id"`
		Sequence    int           `json:"sequence"`
		Status      domain.Status `json:"status"`
		EventType   string        `json:"event_type"`
		Description string        `json:"description"`
		Location    string        `json:"location"`
		OccurredAt  time.Time     `json:"occurred_at"`
	} `json:"events"`
}

func (c *mockLogisticsClient) Dispatch(
	ctx context.Context,
	input application.ProviderShipmentRequest,
) (*application.ProviderShipmentResult, error) {
	var payload bytes.Buffer
	err := json.NewEncoder(&payload).Encode(createShipmentRequest{
		MerchantOrderNo: input.MerchantOrderNo,
		ItemSummary:     input.ItemSummary,
		Carrier:         input.Carrier,
		ReceiverName:    input.ReceiverName,
		ReceiverPhone:   input.ReceiverPhone,
		ReceiverAddress: input.ReceiverAddress,
		NotifyURL:       input.NotifyURL,
	})
	if err != nil {
		return nil, fmt.Errorf("encode mock logistics request: %w", err)
	}

	created, err := c.request(ctx, http.MethodPost, createShipmentPath, payload.Bytes())
	if err != nil {
		return nil, err
	}
	if created.MerchantOrderNo != input.MerchantOrderNo {
		return nil, domain.ErrProviderInvalid
	}

	outboundPath := createShipmentPath + "/" + url.PathEscape(created.ShipmentNo) + "/outbound"
	outbound, err := c.request(ctx, http.MethodPost, outboundPath, nil)
	if err != nil {
		return nil, err
	}
	if outbound.ShipmentNo != created.ShipmentNo ||
		outbound.MerchantOrderNo != input.MerchantOrderNo ||
		outbound.Status == "" ||
		outbound.Status == "pending_outbound" {
		return nil, domain.ErrProviderInvalid
	}

	return outbound.result(), nil
}

func (client *mockLogisticsClient) GetShipment(ctx context.Context, shipmentNo string) (*application.ProviderShipmentResult, error) {
	response, err := client.request(ctx, http.MethodGet, createShipmentPath+"/"+url.PathEscape(shipmentNo), nil)
	if err != nil {
		return nil, err
	}
	return response.result(), nil
}

func (response *shipmentResponse) result() *application.ProviderShipmentResult {
	result := &application.ProviderShipmentResult{
		ShipmentNo:      response.ShipmentNo,
		MerchantNo:      response.MerchantOrderNo,
		TrackingNo:      response.TrackingNo,
		Carrier:         response.Carrier,
		Status:          domain.Status(response.Status),
		OriginCity:      response.OriginCity,
		DestinationCity: response.DestinationCity,
		CurrentLocation: response.CurrentLocation,
		DispatchedAt:    response.DispatchedAt,
		DeliveredAt:     response.DeliveredAt,
		Events:          make([]domain.Event, 0, len(response.Events)),
	}
	for _, event := range response.Events {
		if event.Sequence == 1 && event.Status == "pending_outbound" && event.EventType == "shipment.created" {
			continue
		}
		result.Events = append(result.Events, domain.Event{
			EventID:     event.EventID,
			Sequence:    event.Sequence,
			Status:      event.Status,
			EventType:   event.EventType,
			Description: event.Description,
			Location:    event.Location,
			OccurredAt:  event.OccurredAt,
		})
	}
	return result
}

func (c *mockLogisticsClient) request(
	ctx context.Context,
	method string,
	path string,
	payload []byte,
) (*shipmentResponse, error) {
	endpoint := c.baseURL.ResolveReference(&url.URL{Path: path})
	response, err := c.session.Do(ctx, func() (*http.Request, error) {
		var body io.Reader
		if payload != nil {
			body = bytes.NewReader(payload)
		}
		request, err := http.NewRequest(method, endpoint.String(), body)
		if err != nil {
			return nil, fmt.Errorf("create mock logistics request: %w", err)
		}
		request.Header.Set("Accept", "application/json")
		if payload != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		return request, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrProviderUnavailable, err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %v", domain.ErrProviderUnavailable, err)
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		if response.StatusCode >= http.StatusInternalServerError ||
			response.StatusCode == http.StatusTooManyRequests ||
			response.StatusCode == http.StatusRequestTimeout ||
			response.StatusCode == http.StatusUnauthorized ||
			response.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf(
				"%w: status %d",
				domain.ErrProviderUnavailable,
				response.StatusCode,
			)
		}
		return nil, fmt.Errorf(
			"%w: status %d",
			domain.ErrProviderInvalid,
			response.StatusCode,
		)
	}

	var result shipmentResponse
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", domain.ErrProviderInvalid, err)
	}
	if strings.TrimSpace(result.ShipmentNo) == "" {
		return nil, domain.ErrProviderInvalid
	}
	return &result, nil
}
