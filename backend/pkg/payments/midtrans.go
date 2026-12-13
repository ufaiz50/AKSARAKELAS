package payments

import (
	"bytes"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/models"
)

// MidtransGateway integrates with Midtrans Core API v2 (QRIS & Virtual Accounts)
// and verifies webhook notifications using SHA-512(order_id + status_code + gross_amount + server_key).
type MidtransGateway struct {
	ServerKey    string
	IsProduction bool
	BaseURL      string
	HTTPClient   *http.Client
}

func (g *MidtransGateway) Provider() string {
	return models.PaymentProviderMidtrans
}

func (g *MidtransGateway) endpoint() string {
	if strings.TrimSpace(g.BaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(g.BaseURL), "/")
	}
	if g.IsProduction {
		return "https://api.midtrans.com"
	}
	return "https://api.sandbox.midtrans.com"
}

func (g *MidtransGateway) httpClient() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (g *MidtransGateway) CreateCheckout(ctx context.Context, input CheckoutInput) (*CheckoutOutput, error) {
	if strings.TrimSpace(g.ServerKey) == "" {
		return nil, fmt.Errorf("%w: MIDTRANS_SERVER_KEY is empty", ErrGatewayNotConfigured)
	}
	channel := strings.ToLower(strings.TrimSpace(input.PaymentChannel))
	if !models.IsValidPaymentChannel(channel) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedChannel, input.PaymentChannel)
	}
	expiryDur := defaultExpiryDuration(channel, input.ExpiryMinutes)
	expiryMins := int(expiryDur.Minutes())
	if expiryMins < 5 {
		expiryMins = 5
	}

	payload := map[string]interface{}{
		"transaction_details": map[string]interface{}{
			"order_id":     input.ExternalOrderID,
			"gross_amount": input.AmountIDR,
		},
		"custom_expiry": map[string]interface{}{
			"expiry_duration": expiryMins,
			"unit":            "minute",
		},
		"item_details": []map[string]interface{}{
			{
				"id":       input.InvoiceNumber,
				"price":    input.AmountIDR,
				"quantity": 1,
				"name":     truncatePaymentString(input.PlanName, 50),
			},
		},
	}

	switch channel {
	case models.PaymentChannelQRIS:
		payload["payment_type"] = "qris"
		payload["qris"] = map[string]interface{}{"acquirer": "gopay"}
	case models.PaymentChannelVABCA:
		payload["payment_type"] = "bank_transfer"
		payload["bank_transfer"] = map[string]interface{}{"bank": "bca"}
	case models.PaymentChannelVABNI:
		payload["payment_type"] = "bank_transfer"
		payload["bank_transfer"] = map[string]interface{}{"bank": "bni"}
	case models.PaymentChannelVABRI:
		payload["payment_type"] = "bank_transfer"
		payload["bank_transfer"] = map[string]interface{}{"bank": "bri"}
	case models.PaymentChannelVAPermata:
		payload["payment_type"] = "permata"
	case models.PaymentChannelVAMandiri:
		payload["payment_type"] = "echannel"
		payload["echannel"] = map[string]interface{}{
			"bill_info1": "Aksara Kelas",
			"bill_info2": truncatePaymentString(input.InvoiceNumber, 30),
		}
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedChannel, channel)
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint()+"/v2/charge", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	authHeader := "Basic " + base64.StdEncoding.EncodeToString([]byte(g.ServerKey+":"))
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := g.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("midtrans charge request failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		StatusCode      string `json:"status_code"`
		StatusMessage   string `json:"status_message"`
		TransactionID   string `json:"transaction_id"`
		OrderID         string `json:"order_id"`
		QRString        string `json:"qr_string"`
		PermataVANumber string `json:"permata_va_number"`
		BillKey         string `json:"bill_key"`
		BillerCode      string `json:"biller_code"`
		ExpiryTime      string `json:"expiry_time"`
		VANumbers       []struct {
			Bank     string `json:"bank"`
			VANumber string `json:"va_number"`
		} `json:"va_numbers"`
		Actions []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("midtrans response decode failed (status=%d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 400 || (parsed.StatusCode != "" && !strings.HasPrefix(parsed.StatusCode, "2")) {
		return nil, fmt.Errorf("midtrans charge rejected (%s): %s", parsed.StatusCode, parsed.StatusMessage)
	}

	expiresAt := time.Now().UTC().Add(expiryDur)
	if parsed.ExpiryTime != "" {
		if t, parseErr := parseMidtransTime(parsed.ExpiryTime); parseErr == nil {
			expiresAt = t
		}
	}

	out := &CheckoutOutput{
		Provider:              models.PaymentProviderMidtrans,
		PaymentChannel:        channel,
		ExternalOrderID:       input.ExternalOrderID,
		ExternalTransactionID: strings.TrimSpace(parsed.TransactionID),
		QRString:              strings.TrimSpace(parsed.QRString),
		VABank:                bankNameForChannel(channel),
		ExpiresAt:             expiresAt,
		RawRequestJSON:        string(reqBody),
		RawResponseJSON:       string(respBody),
	}

	if len(parsed.VANumbers) > 0 {
		out.VANumber = strings.TrimSpace(parsed.VANumbers[0].VANumber)
		if b := strings.ToUpper(strings.TrimSpace(parsed.VANumbers[0].Bank)); b != "" {
			out.VABank = b
		}
	} else if parsed.PermataVANumber != "" {
		out.VANumber = strings.TrimSpace(parsed.PermataVANumber)
		out.VABank = "PERMATA"
	} else if parsed.BillKey != "" {
		if parsed.BillerCode != "" {
			out.VANumber = strings.TrimSpace(parsed.BillerCode) + "-" + strings.TrimSpace(parsed.BillKey)
		} else {
			out.VANumber = strings.TrimSpace(parsed.BillKey)
		}
		out.VABank = "MANDIRI"
	}
	for _, a := range parsed.Actions {
		if a.Name == "generate-qr-code" || a.Name == "deeplink-redirect" {
			if out.CheckoutURL == "" {
				out.CheckoutURL = strings.TrimSpace(a.URL)
			}
		}
	}

	return out, nil
}

type midtransWebhookPayload struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionID     string `json:"transaction_id"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
	PaymentType       string `json:"payment_type"`
	SettlementTime    string `json:"settlement_time"`
}

func (g *MidtransGateway) VerifyAndParseWebhook(_ http.Header, rawBody []byte) (*WebhookEvent, error) {
	if strings.TrimSpace(g.ServerKey) == "" {
		return nil, fmt.Errorf("%w: MIDTRANS_SERVER_KEY is empty", ErrGatewayNotConfigured)
	}
	var payload midtransWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}
	if strings.TrimSpace(payload.OrderID) == "" || strings.TrimSpace(payload.StatusCode) == "" || strings.TrimSpace(payload.GrossAmount) == "" {
		return nil, fmt.Errorf("%w: order_id, status_code, and gross_amount are required", ErrInvalidWebhookPayload)
	}

	sum := sha512.Sum512([]byte(payload.OrderID + payload.StatusCode + payload.GrossAmount + g.ServerKey))
	expectedHex := hex.EncodeToString(sum[:])
	providedHex := strings.ToLower(strings.TrimSpace(payload.SignatureKey))
	if !constantTimeStringEqual(expectedHex, providedHex) {
		return nil, ErrInvalidSignature
	}

	amount, err := parseExactIDRString(payload.GrossAmount)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}

	status := mapMidtransStatus(payload.TransactionStatus, payload.FraudStatus)
	if status == "" {
		return nil, fmt.Errorf("%w: unsupported transaction_status %q", ErrInvalidWebhookPayload, payload.TransactionStatus)
	}

	var paidAt *time.Time
	if strings.TrimSpace(payload.SettlementTime) != "" {
		if t, parseErr := parseMidtransTime(payload.SettlementTime); parseErr == nil {
			paidAt = &t
		}
	}

	eventID := strings.TrimSpace(payload.TransactionID)
	if eventID != "" {
		eventID = eventID + ":" + strings.ToLower(strings.TrimSpace(payload.TransactionStatus))
	} else {
		eventID = payload.OrderID + ":" + strings.ToLower(strings.TrimSpace(payload.TransactionStatus))
	}

	return &WebhookEvent{
		Provider:              models.PaymentProviderMidtrans,
		WebhookEventID:        eventID,
		ExternalOrderID:       strings.TrimSpace(payload.OrderID),
		ExternalTransactionID: strings.TrimSpace(payload.TransactionID),
		Status:                status,
		SettledAmountIDR:      amount,
		PaidAt:                paidAt,
		PaymentChannel:        strings.ToLower(strings.TrimSpace(payload.PaymentType)),
		RawStatus:             payload.TransactionStatus,
	}, nil
}

func mapMidtransStatus(txStatus, fraudStatus string) string {
	ts := strings.ToLower(strings.TrimSpace(txStatus))
	fs := strings.ToLower(strings.TrimSpace(fraudStatus))
	switch ts {
	case "settlement":
		return models.PaymentStatusPaid
	case "capture":
		if fs == "challenge" {
			return models.PaymentStatusPending
		}
		if fs == "deny" {
			return models.PaymentStatusFailed
		}
		return models.PaymentStatusPaid
	case "pending":
		return models.PaymentStatusPending
	case "expire":
		return models.PaymentStatusExpired
	case "deny", "cancel", "failure":
		return models.PaymentStatusFailed
	case "refund", "partial_refund":
		return models.PaymentStatusRefunded
	default:
		return ""
	}
}

func parseMidtransTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05 -0700",
		"2006-01-02 15:04:05",
	}
	wib := time.FixedZone("WIB", 7*3600)
	for _, layout := range layouts {
		if layout == "2006-01-02 15:04:05" {
			if t, err := time.ParseInLocation(layout, raw, wib); err == nil {
				return t.UTC(), nil
			}
			continue
		}
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid timestamp: %s", raw)
}

func truncatePaymentString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
