package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"golang-rest-api-template/pkg/models"
)

var (
	ErrInvalidSignature      = errors.New("invalid webhook signature")
	ErrGatewayNotConfigured  = errors.New("payment gateway is not configured")
	ErrUnsupportedProvider   = errors.New("unsupported payment provider")
	ErrUnsupportedChannel    = errors.New("unsupported payment channel")
	ErrInvalidWebhookPayload = errors.New("invalid webhook payload")
)

// CheckoutInput defines the provider-agnostic input to initiate a QRIS or VA payment.
type CheckoutInput struct {
	ExternalOrderID string
	InvoiceID       string
	InvoiceNumber   string
	SchoolID        string
	SchoolName      string
	SchoolEmail     string
	SchoolPhone     string
	PlanName        string
	AmountIDR       int64
	PaymentChannel  string
	ExpiryMinutes   int
	CallbackURL     string
}

// CheckoutOutput contains normalized checkout artifacts returned by a gateway adapter.
type CheckoutOutput struct {
	Provider              string
	PaymentChannel        string
	ExternalOrderID       string
	ExternalTransactionID string
	CheckoutURL           string
	QRString              string
	VANumber              string
	VABank                string
	ExpiresAt             time.Time
	RawRequestJSON        string
	RawResponseJSON       string
}

// WebhookEvent is the verified, normalized event produced by VerifyAndParseWebhook.
type WebhookEvent struct {
	Provider              string
	WebhookEventID        string
	ExternalOrderID       string
	ExternalTransactionID string
	Status                string
	SettledAmountIDR      int64
	PaidAt                *time.Time
	PaymentChannel        string
	RawStatus             string
}

// Gateway is the pluggable Indonesian payment gateway abstraction.
type Gateway interface {
	Provider() string
	CreateCheckout(ctx context.Context, input CheckoutInput) (*CheckoutOutput, error)
	VerifyAndParseWebhook(headers http.Header, rawBody []byte) (*WebhookEvent, error)
}

// IsProductionEnvironment reports whether the runtime is configured as production.
func IsProductionEnvironment(ginMode string) bool {
	if strings.EqualFold(strings.TrimSpace(ginMode), "release") {
		return true
	}
	for _, key := range []string{"ENV", "APP_ENV", "GO_ENV"} {
		v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
		if v == "production" || v == "prod" {
			return true
		}
	}
	return false
}

// ActiveProviderName returns the active provider name from override or PAYMENT_PROVIDER env.
func ActiveProviderName(providerOverride string) string {
	p := strings.ToLower(strings.TrimSpace(providerOverride))
	if p == "" {
		p = strings.ToLower(strings.TrimSpace(os.Getenv("PAYMENT_PROVIDER")))
	}
	if p == "" {
		return models.PaymentProviderMock
	}
	return p
}

// NewGatewayFromEnv constructs a Gateway adapter configured from environment variables.
func NewGatewayFromEnv(providerOverride string) (Gateway, error) {
	provider := ActiveProviderName(providerOverride)
	isProd := strings.EqualFold(strings.TrimSpace(os.Getenv("PAYMENT_IS_PRODUCTION")), "true") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production")

	switch provider {
	case models.PaymentProviderMock:
		return &MockGateway{
			WebhookSecret: strings.TrimSpace(os.Getenv("PAYMENT_MOCK_WEBHOOK_SECRET")),
			BaseURL:       strings.TrimSpace(os.Getenv("PAYMENT_MOCK_BASE_URL")),
		}, nil
	case models.PaymentProviderMidtrans:
		return &MidtransGateway{
			ServerKey:    strings.TrimSpace(os.Getenv("MIDTRANS_SERVER_KEY")),
			IsProduction: isProd || strings.EqualFold(strings.TrimSpace(os.Getenv("MIDTRANS_IS_PRODUCTION")), "true"),
			BaseURL:      strings.TrimSpace(os.Getenv("MIDTRANS_BASE_URL")),
		}, nil
	case models.PaymentProviderXendit:
		xenditSecretKey := strings.TrimSpace(os.Getenv("XENDIT_SECRET_KEY"))
		if xenditSecretKey == "" {
			xenditSecretKey = strings.TrimSpace(os.Getenv("XENDIT_API_KEY"))
		}
		return &XenditGateway{
			SecretKey:     xenditSecretKey,
			CallbackToken: strings.TrimSpace(os.Getenv("XENDIT_CALLBACK_TOKEN")),
			BaseURL:       strings.TrimSpace(os.Getenv("XENDIT_BASE_URL")),
		}, nil
	case models.PaymentProviderTripay:
		return &TripayGateway{
			APIKey:       strings.TrimSpace(os.Getenv("TRIPAY_API_KEY")),
			PrivateKey:   strings.TrimSpace(os.Getenv("TRIPAY_PRIVATE_KEY")),
			MerchantCode: strings.TrimSpace(os.Getenv("TRIPAY_MERCHANT_CODE")),
			IsProduction: isProd || strings.EqualFold(strings.TrimSpace(os.Getenv("TRIPAY_IS_PRODUCTION")), "true"),
			BaseURL:      strings.TrimSpace(os.Getenv("TRIPAY_BASE_URL")),
		}, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedProvider, provider)
	}
}

func defaultExpiryDuration(channel string, expiryMinutes int) time.Duration {
	if expiryMinutes > 0 {
		return time.Duration(expiryMinutes) * time.Minute
	}
	if strings.ToLower(strings.TrimSpace(channel)) == models.PaymentChannelQRIS {
		return 60 * time.Minute
	}
	return 24 * time.Hour
}

func bankNameForChannel(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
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

func verifyHMACSHA256Hex(rawBody []byte, secret, providedHex string) bool {
	if strings.TrimSpace(secret) == "" {
		return false
	}
	providedHex = strings.TrimSpace(providedHex)
	providedHex = strings.TrimPrefix(strings.ToLower(providedHex), "sha256=")
	providedBytes, err := hex.DecodeString(providedHex)
	if err != nil || len(providedBytes) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	return hmac.Equal(expected, providedBytes)
}

func constantTimeStringEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// parseExactIDRString parses Indonesian Rupiah amounts formatted as integer or decimal
// strings (e.g. "400000" or "400000.00") into exact int64 IDR. Rejects non-zero fractions.
func parseExactIDRString(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("empty amount")
	}
	if !strings.Contains(s, ".") {
		val, err := strconv.ParseInt(s, 10, 64)
		if err != nil || val < 0 {
			return 0, fmt.Errorf("invalid integer amount: %s", raw)
		}
		return val, nil
	}
	parts := strings.Split(s, ".")
	if len(parts) != 2 {
		return 0, fmt.Errorf("invalid decimal amount: %s", raw)
	}
	for _, r := range parts[1] {
		if r != '0' {
			return 0, fmt.Errorf("non-zero fractional IDR amount not supported: %s", raw)
		}
	}
	val, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || val < 0 {
		return 0, fmt.Errorf("invalid amount: %s", raw)
	}
	return val, nil
}

func parseExactIDRFloat(v float64) (int64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, fmt.Errorf("invalid numeric amount")
	}
	rounded := math.Round(v)
	if math.Abs(v-rounded) > 1e-6 {
		return 0, fmt.Errorf("fractional IDR amount not supported")
	}
	return int64(rounded), nil
}
