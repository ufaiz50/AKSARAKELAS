package payments

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/models"
)

// XenditGateway integrates with Xendit Invoice v2 (QRIS & Virtual Accounts)
// and verifies webhook callbacks via constant-time X-Callback-Token comparison.
type XenditGateway struct {
	SecretKey     string
	CallbackToken string
	BaseURL       string
	HTTPClient    *http.Client
}

func (g *XenditGateway) Provider() string {
	return models.PaymentProviderXendit
}

func (g *XenditGateway) endpoint() string {
	if strings.TrimSpace(g.BaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(g.BaseURL), "/")
	}
	return "https://api.xendit.co"
}

func (g *XenditGateway) httpClient() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (g *XenditGateway) CreateCheckout(ctx context.Context, input CheckoutInput) (*CheckoutOutput, error) {
	if strings.TrimSpace(g.SecretKey) == "" {
		return nil, fmt.Errorf("%w: XENDIT_SECRET_KEY is empty", ErrGatewayNotConfigured)
	}
	channel := strings.ToLower(strings.TrimSpace(input.PaymentChannel))
	if !models.IsValidPaymentChannel(channel) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedChannel, input.PaymentChannel)
	}
	xMethod := mapChannelToXenditMethod(channel)
	if xMethod == "" {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedChannel, channel)
	}

	expiryDur := defaultExpiryDuration(channel, input.ExpiryMinutes)
	payload := map[string]interface{}{
		"external_id":      input.ExternalOrderID,
		"amount":           input.AmountIDR,
		"currency":         "IDR",
		"invoice_duration": int(expiryDur.Seconds()),
		"description":      fmt.Sprintf("Langganan Aksara Kelas - %s (%s)", input.PlanName, input.InvoiceNumber),
		"payment_methods":  []string{xMethod},
	}
	if strings.TrimSpace(input.SchoolEmail) != "" {
		payload["payer_email"] = strings.TrimSpace(input.SchoolEmail)
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint()+"/v2/invoices", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(g.SecretKey+":")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := g.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("xendit invoice request failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		ID             string `json:"id"`
		ExternalID     string `json:"external_id"`
		InvoiceURL     string `json:"invoice_url"`
		ExpiryDate     string `json:"expiry_date"`
		Message        string `json:"message"`
		ErrorCode      string `json:"error_code"`
		AvailableBanks []struct {
			BankCode          string `json:"bank_code"`
			BankAccountNumber string `json:"bank_account_number"`
		} `json:"available_banks"`
		AvailableQRCodes []struct {
			QRCodeType string `json:"qr_code_type"`
			QRString   string `json:"qr_string"`
		} `json:"available_qr_codes"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("xendit response decode failed (status=%d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 400 || parsed.ErrorCode != "" {
		return nil, fmt.Errorf("xendit invoice rejected (%s): %s", parsed.ErrorCode, parsed.Message)
	}

	expiresAt := time.Now().UTC().Add(expiryDur)
	if parsed.ExpiryDate != "" {
		if t, parseErr := time.Parse(time.RFC3339, parsed.ExpiryDate); parseErr == nil {
			expiresAt = t.UTC()
		}
	}

	out := &CheckoutOutput{
		Provider:              models.PaymentProviderXendit,
		PaymentChannel:        channel,
		ExternalOrderID:       input.ExternalOrderID,
		ExternalTransactionID: strings.TrimSpace(parsed.ID),
		CheckoutURL:           strings.TrimSpace(parsed.InvoiceURL),
		VABank:                bankNameForChannel(channel),
		ExpiresAt:             expiresAt,
		RawRequestJSON:        string(reqBody),
		RawResponseJSON:       string(respBody),
	}
	if len(parsed.AvailableBanks) > 0 {
		out.VANumber = strings.TrimSpace(parsed.AvailableBanks[0].BankAccountNumber)
		if b := strings.ToUpper(strings.TrimSpace(parsed.AvailableBanks[0].BankCode)); b != "" {
			out.VABank = b
		}
	}
	if len(parsed.AvailableQRCodes) > 0 {
		out.QRString = strings.TrimSpace(parsed.AvailableQRCodes[0].QRString)
	}
	return out, nil
}

type xenditWebhookPayload struct {
	ID             string   `json:"id"`
	ExternalID     string   `json:"external_id"`
	Status         string   `json:"status"`
	Amount         float64  `json:"amount"`
	PaidAmount     *float64 `json:"paid_amount"`
	PaidAt         string   `json:"paid_at"`
	PaymentChannel string   `json:"payment_channel"`
	PaymentMethod  string   `json:"payment_method"`
}

func (g *XenditGateway) VerifyAndParseWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	if strings.TrimSpace(g.CallbackToken) == "" {
		return nil, fmt.Errorf("%w: XENDIT_CALLBACK_TOKEN is empty", ErrGatewayNotConfigured)
	}
	provided := ""
	if headers != nil {
		provided = strings.TrimSpace(headers.Get("X-Callback-Token"))
	}
	if !constantTimeStringEqual(g.CallbackToken, provided) {
		return nil, ErrInvalidSignature
	}

	var payload xenditWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}
	if strings.TrimSpace(payload.ExternalID) == "" {
		return nil, fmt.Errorf("%w: external_id is required", ErrInvalidWebhookPayload)
	}

	status := mapXenditStatus(payload.Status)
	if status == "" {
		return nil, fmt.Errorf("%w: unsupported status %q", ErrInvalidWebhookPayload, payload.Status)
	}

	rawAmt := payload.Amount
	if payload.PaidAmount != nil {
		rawAmt = *payload.PaidAmount
	}
	amount, err := parseExactIDRFloat(rawAmt)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}

	var paidAt *time.Time
	if strings.TrimSpace(payload.PaidAt) != "" {
		if t, parseErr := time.Parse(time.RFC3339, strings.TrimSpace(payload.PaidAt)); parseErr == nil {
			u := t.UTC()
			paidAt = &u
		}
	}

	eventID := strings.TrimSpace(payload.ID)
	if eventID != "" {
		eventID = eventID + ":" + strings.ToLower(strings.TrimSpace(payload.Status))
	} else {
		eventID = strings.TrimSpace(payload.ExternalID) + ":" + strings.ToLower(strings.TrimSpace(payload.Status))
	}

	return &WebhookEvent{
		Provider:              models.PaymentProviderXendit,
		WebhookEventID:        eventID,
		ExternalOrderID:       strings.TrimSpace(payload.ExternalID),
		ExternalTransactionID: strings.TrimSpace(payload.ID),
		Status:                status,
		SettledAmountIDR:      amount,
		PaidAt:                paidAt,
		PaymentChannel:        strings.ToLower(strings.TrimSpace(payload.PaymentChannel)),
		RawStatus:             payload.Status,
	}, nil
}

func mapChannelToXenditMethod(channel string) string {
	switch channel {
	case models.PaymentChannelQRIS:
		return "QRIS"
	case models.PaymentChannelVABCA:
		return "BCA"
	case models.PaymentChannelVABNI:
		return "BNI"
	case models.PaymentChannelVABRI:
		return "BRI"
	case models.PaymentChannelVAMandiri:
		return "MANDIRI"
	case models.PaymentChannelVAPermata:
		return "PERMATA"
	default:
		return ""
	}
}

func mapXenditStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "PAID", "SETTLED":
		return models.PaymentStatusPaid
	case "PENDING":
		return models.PaymentStatusPending
	case "EXPIRED":
		return models.PaymentStatusExpired
	case "FAILED":
		return models.PaymentStatusFailed
	case "REFUNDED":
		return models.PaymentStatusRefunded
	default:
		return ""
	}
}
