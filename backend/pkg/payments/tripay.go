package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang-rest-api-template/pkg/models"
)

// TripayGateway integrates with Tripay Closed Payment API (QRIS & Virtual Accounts)
// and verifies webhook callbacks via HMAC-SHA256(rawBody, TRIPAY_PRIVATE_KEY) == X-Callback-Signature.
type TripayGateway struct {
	APIKey       string
	PrivateKey   string
	MerchantCode string
	IsProduction bool
	BaseURL      string
	HTTPClient   *http.Client
}

func (g *TripayGateway) Provider() string {
	return models.PaymentProviderTripay
}

func (g *TripayGateway) endpoint() string {
	if strings.TrimSpace(g.BaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(g.BaseURL), "/")
	}
	if g.IsProduction {
		return "https://tripay.co.id/api"
	}
	return "https://tripay.co.id/api-sandbox"
}

func (g *TripayGateway) httpClient() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (g *TripayGateway) CreateCheckout(ctx context.Context, input CheckoutInput) (*CheckoutOutput, error) {
	if strings.TrimSpace(g.APIKey) == "" || strings.TrimSpace(g.PrivateKey) == "" || strings.TrimSpace(g.MerchantCode) == "" {
		return nil, fmt.Errorf("%w: TRIPAY_API_KEY, TRIPAY_PRIVATE_KEY, and TRIPAY_MERCHANT_CODE are required", ErrGatewayNotConfigured)
	}
	channel := strings.ToLower(strings.TrimSpace(input.PaymentChannel))
	method := mapChannelToTripayMethod(channel)
	if method == "" {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedChannel, input.PaymentChannel)
	}

	expiryDur := defaultExpiryDuration(channel, input.ExpiryMinutes)
	expiresAt := time.Now().UTC().Add(expiryDur)

	mac := hmac.New(sha256.New, []byte(g.PrivateKey))
	mac.Write([]byte(g.MerchantCode + input.ExternalOrderID + strconv.FormatInt(input.AmountIDR, 10)))
	signature := hex.EncodeToString(mac.Sum(nil))

	customerName := strings.TrimSpace(input.SchoolName)
	if customerName == "" {
		customerName = "Sekolah Aksara Kelas"
	}
	customerEmail := strings.TrimSpace(input.SchoolEmail)
	if customerEmail == "" {
		customerEmail = "billing@aksarakelas.id"
	}
	customerPhone := strings.TrimSpace(input.SchoolPhone)
	if customerPhone == "" {
		customerPhone = "081200000000"
	}

	payload := map[string]interface{}{
		"method":         method,
		"merchant_ref":   input.ExternalOrderID,
		"amount":         input.AmountIDR,
		"customer_name":  customerName,
		"customer_email": customerEmail,
		"customer_phone": customerPhone,
		"order_items": []map[string]interface{}{
			{
				"sku":      input.InvoiceNumber,
				"name":     truncatePaymentString(input.PlanName, 80),
				"price":    input.AmountIDR,
				"quantity": 1,
			},
		},
		"expired_time": expiresAt.Unix(),
		"signature":    signature,
	}
	if strings.TrimSpace(input.CallbackURL) != "" {
		payload["callback_url"] = strings.TrimSpace(input.CallbackURL)
	}

	reqBody, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint()+"/transaction/create", bytes.NewReader(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := g.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("tripay transaction create failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			Reference   string `json:"reference"`
			MerchantRef string `json:"merchant_ref"`
			CheckoutURL string `json:"checkout_url"`
			QRString    string `json:"qr_string"`
			PayCode     string `json:"pay_code"`
			ExpiredTime int64  `json:"expired_time"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("tripay response decode failed (status=%d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode >= 400 || !parsed.Success {
		return nil, fmt.Errorf("tripay transaction rejected: %s", parsed.Message)
	}

	if parsed.Data.ExpiredTime > 0 {
		expiresAt = time.Unix(parsed.Data.ExpiredTime, 0).UTC()
	}

	out := &CheckoutOutput{
		Provider:              models.PaymentProviderTripay,
		PaymentChannel:        channel,
		ExternalOrderID:       input.ExternalOrderID,
		ExternalTransactionID: strings.TrimSpace(parsed.Data.Reference),
		CheckoutURL:           strings.TrimSpace(parsed.Data.CheckoutURL),
		QRString:              strings.TrimSpace(parsed.Data.QRString),
		VABank:                bankNameForChannel(channel),
		ExpiresAt:             expiresAt,
		RawRequestJSON:        string(reqBody),
		RawResponseJSON:       string(respBody),
	}
	if channel != models.PaymentChannelQRIS {
		out.VANumber = strings.TrimSpace(parsed.Data.PayCode)
	}
	return out, nil
}

type tripayWebhookPayload struct {
	Reference         string `json:"reference"`
	MerchantRef       string `json:"merchant_ref"`
	PaymentMethodCode string `json:"payment_method_code"`
	TotalAmount       int64  `json:"total_amount"`
	AmountReceived    int64  `json:"amount_received"`
	Status            string `json:"status"`
	PaidAt            *int64 `json:"paid_at"`
}

func (g *TripayGateway) VerifyAndParseWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error) {
	if strings.TrimSpace(g.PrivateKey) == "" {
		return nil, fmt.Errorf("%w: TRIPAY_PRIVATE_KEY is empty", ErrGatewayNotConfigured)
	}
	sig := ""
	if headers != nil {
		sig = headers.Get("X-Callback-Signature")
	}
	if !verifyHMACSHA256Hex(rawBody, g.PrivateKey, sig) {
		return nil, ErrInvalidSignature
	}

	var payload tripayWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidWebhookPayload, err)
	}
	if strings.TrimSpace(payload.MerchantRef) == "" {
		return nil, fmt.Errorf("%w: merchant_ref is required", ErrInvalidWebhookPayload)
	}

	status := mapTripayStatus(payload.Status)
	if status == "" {
		return nil, fmt.Errorf("%w: unsupported status %q", ErrInvalidWebhookPayload, payload.Status)
	}

	var paidAt *time.Time
	if payload.PaidAt != nil && *payload.PaidAt > 0 {
		t := time.Unix(*payload.PaidAt, 0).UTC()
		paidAt = &t
	}

	eventID := strings.TrimSpace(payload.Reference)
	if eventID != "" {
		eventID = eventID + ":" + strings.ToLower(strings.TrimSpace(payload.Status))
	} else {
		eventID = strings.TrimSpace(payload.MerchantRef) + ":" + strings.ToLower(strings.TrimSpace(payload.Status))
	}

	return &WebhookEvent{
		Provider:              models.PaymentProviderTripay,
		WebhookEventID:        eventID,
		ExternalOrderID:       strings.TrimSpace(payload.MerchantRef),
		ExternalTransactionID: strings.TrimSpace(payload.Reference),
		Status:                status,
		SettledAmountIDR:      payload.TotalAmount,
		PaidAt:                paidAt,
		PaymentChannel:        strings.ToLower(strings.TrimSpace(payload.PaymentMethodCode)),
		RawStatus:             payload.Status,
	}, nil
}

func mapChannelToTripayMethod(channel string) string {
	switch channel {
	case models.PaymentChannelQRIS:
		return "QRIS"
	case models.PaymentChannelVABCA:
		return "BCAVA"
	case models.PaymentChannelVABNI:
		return "BNIVA"
	case models.PaymentChannelVABRI:
		return "BRIVA"
	case models.PaymentChannelVAMandiri:
		return "MANDIRIVA"
	case models.PaymentChannelVAPermata:
		return "PERMATAVA"
	default:
		return ""
	}
}

func mapTripayStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "PAID":
		return models.PaymentStatusPaid
	case "UNPAID":
		return models.PaymentStatusPending
	case "EXPIRED":
		return models.PaymentStatusExpired
	case "FAILED":
		return models.PaymentStatusFailed
	case "REFUND":
		return models.PaymentStatusRefunded
	default:
		return ""
	}
}
