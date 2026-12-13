package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang-rest-api-template/pkg/models"

	"github.com/stretchr/testify/assert"
)

func TestGateway_MockCheckoutAndSignature(t *testing.T) {
	gw := &MockGateway{WebhookSecret: "mock-secret-xyz"}
	assert.Equal(t, models.PaymentProviderMock, gw.Provider())

	// QRIS checkout is deterministic and generates EMVCo-like QR string
	inQR := CheckoutInput{
		ExternalOrderID: "AK-ORDER-QRIS-001",
		InvoiceID:       "inv-1",
		InvoiceNumber:   "INV-202612-SMPN1-001",
		SchoolID:        "school-1",
		PlanName:        "Paket Tahunan",
		AmountIDR:       400000,
		PaymentChannel:  models.PaymentChannelQRIS,
	}
	out1, err := gw.CreateCheckout(context.Background(), inQR)
	assert.NoError(t, err)
	out2, err := gw.CreateCheckout(context.Background(), inQR)
	assert.NoError(t, err)
	assert.NotEmpty(t, out1.QRString)
	assert.Equal(t, out1.QRString, out2.QRString)
	assert.Empty(t, out1.VANumber)
	assert.Contains(t, out1.QRString, "5406400000")
	assert.Contains(t, out1.CheckoutURL, "AK-ORDER-QRIS-001")

	// VA checkout is deterministic and assigns bank + VA number
	inVA := inQR
	inVA.ExternalOrderID = "AK-ORDER-VABCA-001"
	inVA.PaymentChannel = models.PaymentChannelVABCA
	vaOut, err := gw.CreateCheckout(context.Background(), inVA)
	assert.NoError(t, err)
	assert.Equal(t, "BCA", vaOut.VABank)
	assert.True(t, len(vaOut.VANumber) == 16)
	assert.Empty(t, vaOut.QRString)

	// Valid webhook signature
	raw := []byte(`{"event_id":"evt-1","external_order_id":"AK-ORDER-QRIS-001","status":"paid","amount_idr":400000,"paid_at":"2026-12-12T10:00:00Z"}`)
	hdr := http.Header{}
	hdr.Set("X-Mock-Signature", SignMockWebhook("mock-secret-xyz", raw))
	evt, err := gw.VerifyAndParseWebhook(hdr, raw)
	assert.NoError(t, err)
	assert.Equal(t, models.PaymentStatusPaid, evt.Status)
	assert.Equal(t, "AK-ORDER-QRIS-001", evt.ExternalOrderID)
	assert.Equal(t, int64(400000), evt.SettledAmountIDR)
	assert.Equal(t, "evt-1", evt.WebhookEventID)
	assert.NotNil(t, evt.PaidAt)

	// Tampered signature rejected
	badHdr := http.Header{}
	badHdr.Set("X-Mock-Signature", SignMockWebhook("wrong-secret", raw))
	_, err = gw.VerifyAndParseWebhook(badHdr, raw)
	assert.True(t, errors.Is(err, ErrInvalidSignature))

	// Missing secret fails closed
	unconfigured := &MockGateway{WebhookSecret: ""}
	_, err = unconfigured.VerifyAndParseWebhook(hdr, raw)
	assert.True(t, errors.Is(err, ErrGatewayNotConfigured))

	// Status mapping coverage
	for rawStatus, want := range map[string]string{
		"paid":       models.PaymentStatusPaid,
		"settlement": models.PaymentStatusPaid,
		"pending":    models.PaymentStatusPending,
		"expired":    models.PaymentStatusExpired,
		"failed":     models.PaymentStatusFailed,
		"refunded":   models.PaymentStatusRefunded,
	} {
		body := []byte(`{"external_order_id":"ORD-1","status":"` + rawStatus + `","amount_idr":400000}`)
		h := http.Header{}
		h.Set("X-Mock-Signature", SignMockWebhook("mock-secret-xyz", body))
		e, parseErr := gw.VerifyAndParseWebhook(h, body)
		assert.NoError(t, parseErr, "status=%s", rawStatus)
		assert.Equal(t, want, e.Status)
	}
}

func TestGateway_MidtransSignatureAndCheckout(t *testing.T) {
	serverKey := "SB-Mid-server-TESTKEY123"

	makeMidtransBody := func(orderID, statusCode, grossAmount, txStatus, fraudStatus, key string) []byte {
		sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + key))
		payload := map[string]interface{}{
			"order_id":           orderID,
			"status_code":        statusCode,
			"gross_amount":       grossAmount,
			"signature_key":      hex.EncodeToString(sum[:]),
			"transaction_id":     "mid-tx-99",
			"transaction_status": txStatus,
			"fraud_status":       fraudStatus,
			"payment_type":       "qris",
			"settlement_time":    "2026-12-12 14:30:00",
		}
		b, _ := json.Marshal(payload)
		return b
	}

	gw := &MidtransGateway{ServerKey: serverKey}

	// Valid settlement
	body := makeMidtransBody("ORD-MID-1", "200", "400000.00", "settlement", "accept", serverKey)
	evt, err := gw.VerifyAndParseWebhook(nil, body)
	assert.NoError(t, err)
	assert.Equal(t, models.PaymentProviderMidtrans, evt.Provider)
	assert.Equal(t, "ORD-MID-1", evt.ExternalOrderID)
	assert.Equal(t, models.PaymentStatusPaid, evt.Status)
	assert.Equal(t, int64(400000), evt.SettledAmountIDR)
	assert.Equal(t, "mid-tx-99:settlement", evt.WebhookEventID)
	assert.NotNil(t, evt.PaidAt)

	// Invalid signature
	badBody := makeMidtransBody("ORD-MID-1", "200", "400000.00", "settlement", "accept", "WRONG-KEY")
	_, err = gw.VerifyAndParseWebhook(nil, badBody)
	assert.True(t, errors.Is(err, ErrInvalidSignature))

	// Empty server key fails closed
	emptyGW := &MidtransGateway{ServerKey: ""}
	_, err = emptyGW.VerifyAndParseWebhook(nil, body)
	assert.True(t, errors.Is(err, ErrGatewayNotConfigured))

	// Status mappings
	cases := []struct {
		txStatus string
		fraud    string
		want     string
	}{
		{"capture", "accept", models.PaymentStatusPaid},
		{"capture", "challenge", models.PaymentStatusPending},
		{"capture", "deny", models.PaymentStatusFailed},
		{"pending", "", models.PaymentStatusPending},
		{"expire", "", models.PaymentStatusExpired},
		{"deny", "", models.PaymentStatusFailed},
		{"cancel", "", models.PaymentStatusFailed},
		{"refund", "", models.PaymentStatusRefunded},
	}
	for _, tc := range cases {
		b := makeMidtransBody("ORD-MID-2", "200", "400000.00", tc.txStatus, tc.fraud, serverKey)
		e, parseErr := gw.VerifyAndParseWebhook(nil, b)
		assert.NoError(t, parseErr, "txStatus=%s fraud=%s", tc.txStatus, tc.fraud)
		assert.Equal(t, tc.want, e.Status)
	}

	// Checkout HTTP stub
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/charge", r.URL.Path)
		assert.Contains(t, r.Header.Get("Authorization"), "Basic ")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status_code":"201","transaction_id":"tx-mid-1","order_id":"ORD-MID-3","qr_string":"000201QRIS","actions":[{"name":"generate-qr-code","url":"https://api.sandbox.midtrans.com/qr/1"}],"expiry_time":"2026-12-13 10:00:00 +0700"}`))
	}))
	defer srv.Close()

	gw.BaseURL = srv.URL
	gw.HTTPClient = srv.Client()
	out, err := gw.CreateCheckout(context.Background(), CheckoutInput{
		ExternalOrderID: "ORD-MID-3",
		InvoiceNumber:   "INV-001",
		PlanName:        "Paket Tahunan",
		AmountIDR:       400000,
		PaymentChannel:  models.PaymentChannelQRIS,
	})
	assert.NoError(t, err)
	assert.Equal(t, "000201QRIS", out.QRString)
	assert.Equal(t, "tx-mid-1", out.ExternalTransactionID)
	assert.Equal(t, "https://api.sandbox.midtrans.com/qr/1", out.CheckoutURL)
}

func TestGateway_XenditSignatureAndCheckout(t *testing.T) {
	gw := &XenditGateway{
		SecretKey:     "xnd_development_secret",
		CallbackToken: "xendit-cb-token-secret",
	}

	raw := []byte(`{"id":"xnd-inv-1","external_id":"ORD-XND-1","status":"PAID","amount":400000,"paid_amount":400000,"paid_at":"2026-12-12T08:00:00Z","payment_channel":"BCA"}`)
	hdr := http.Header{}
	hdr.Set("X-Callback-Token", "xendit-cb-token-secret")

	evt, err := gw.VerifyAndParseWebhook(hdr, raw)
	assert.NoError(t, err)
	assert.Equal(t, models.PaymentProviderXendit, evt.Provider)
	assert.Equal(t, "ORD-XND-1", evt.ExternalOrderID)
	assert.Equal(t, models.PaymentStatusPaid, evt.Status)
	assert.Equal(t, int64(400000), evt.SettledAmountIDR)
	assert.Equal(t, "xnd-inv-1:paid", evt.WebhookEventID)

	// Invalid token rejected
	badHdr := http.Header{}
	badHdr.Set("X-Callback-Token", "wrong-token")
	_, err = gw.VerifyAndParseWebhook(badHdr, raw)
	assert.True(t, errors.Is(err, ErrInvalidSignature))

	// Empty callback token fails closed
	emptyGW := &XenditGateway{CallbackToken: ""}
	_, err = emptyGW.VerifyAndParseWebhook(hdr, raw)
	assert.True(t, errors.Is(err, ErrGatewayNotConfigured))

	// Status mappings
	for st, want := range map[string]string{
		"PAID":     models.PaymentStatusPaid,
		"SETTLED":  models.PaymentStatusPaid,
		"PENDING":  models.PaymentStatusPending,
		"EXPIRED":  models.PaymentStatusExpired,
		"FAILED":   models.PaymentStatusFailed,
		"REFUNDED": models.PaymentStatusRefunded,
	} {
		b := []byte(`{"id":"x1","external_id":"ORD-XND-2","status":"` + st + `","amount":400000}`)
		e, parseErr := gw.VerifyAndParseWebhook(hdr, b)
		assert.NoError(t, parseErr, "status=%s", st)
		assert.Equal(t, want, e.Status)
	}

	// Checkout HTTP stub
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v2/invoices", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"xnd-inv-2","external_id":"ORD-XND-3","invoice_url":"https://checkout.xendit.co/web/xnd-inv-2","expiry_date":"2026-12-13T10:00:00Z","available_banks":[{"bank_code":"BCA","bank_account_number":"700012345678"}]}`))
	}))
	defer srv.Close()

	gw.BaseURL = srv.URL
	gw.HTTPClient = srv.Client()
	out, err := gw.CreateCheckout(context.Background(), CheckoutInput{
		ExternalOrderID: "ORD-XND-3",
		InvoiceNumber:   "INV-003",
		PlanName:        "Paket Tahunan",
		AmountIDR:       400000,
		PaymentChannel:  models.PaymentChannelVABCA,
	})
	assert.NoError(t, err)
	assert.Equal(t, "700012345678", out.VANumber)
	assert.Equal(t, "BCA", out.VABank)
	assert.Equal(t, "https://checkout.xendit.co/web/xnd-inv-2", out.CheckoutURL)
}

func TestGateway_TripaySignatureAndCheckout(t *testing.T) {
	privKey := "tripay-private-key-secret"
	gw := &TripayGateway{
		APIKey:       "tripay-api-key",
		PrivateKey:   privKey,
		MerchantCode: "T12345",
	}

	signTripay := func(body []byte, key string) string {
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write(body)
		return hex.EncodeToString(mac.Sum(nil))
	}

	paidUnix := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC).Unix()
	raw, _ := json.Marshal(map[string]interface{}{
		"reference":           "DEV-T12345-001",
		"merchant_ref":        "ORD-TRP-1",
		"payment_method_code": "QRIS",
		"total_amount":        400000,
		"amount_received":     397000,
		"status":              "PAID",
		"paid_at":             paidUnix,
	})
	hdr := http.Header{}
	hdr.Set("X-Callback-Signature", signTripay(raw, privKey))

	evt, err := gw.VerifyAndParseWebhook(hdr, raw)
	assert.NoError(t, err)
	assert.Equal(t, models.PaymentProviderTripay, evt.Provider)
	assert.Equal(t, "ORD-TRP-1", evt.ExternalOrderID)
	assert.Equal(t, models.PaymentStatusPaid, evt.Status)
	assert.Equal(t, int64(400000), evt.SettledAmountIDR)
	assert.Equal(t, "DEV-T12345-001:paid", evt.WebhookEventID)
	assert.NotNil(t, evt.PaidAt)
	assert.Equal(t, paidUnix, evt.PaidAt.Unix())

	// Invalid signature rejected
	badHdr := http.Header{}
	badHdr.Set("X-Callback-Signature", signTripay(raw, "wrong-key"))
	_, err = gw.VerifyAndParseWebhook(badHdr, raw)
	assert.True(t, errors.Is(err, ErrInvalidSignature))

	// Empty private key fails closed
	emptyGW := &TripayGateway{PrivateKey: ""}
	_, err = emptyGW.VerifyAndParseWebhook(hdr, raw)
	assert.True(t, errors.Is(err, ErrGatewayNotConfigured))

	// Status mappings
	for st, want := range map[string]string{
		"PAID":    models.PaymentStatusPaid,
		"UNPAID":  models.PaymentStatusPending,
		"EXPIRED": models.PaymentStatusExpired,
		"FAILED":  models.PaymentStatusFailed,
		"REFUND":  models.PaymentStatusRefunded,
	} {
		b := []byte(`{"reference":"REF-1","merchant_ref":"ORD-TRP-2","total_amount":400000,"status":"` + st + `"}`)
		h := http.Header{}
		h.Set("X-Callback-Signature", signTripay(b, privKey))
		e, parseErr := gw.VerifyAndParseWebhook(h, b)
		assert.NoError(t, parseErr, "status=%s", st)
		assert.Equal(t, want, e.Status)
	}

	// Checkout HTTP stub
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/transaction/create", r.URL.Path)
		assert.Equal(t, "Bearer tripay-api-key", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"message":"ok","data":{"reference":"DEV-T12345-002","merchant_ref":"ORD-TRP-3","checkout_url":"https://tripay.co.id/checkout/DEV-T12345-002","pay_code":"12345000999","expired_time":1797200000}}`))
	}))
	defer srv.Close()

	gw.BaseURL = srv.URL
	gw.HTTPClient = srv.Client()
	out, err := gw.CreateCheckout(context.Background(), CheckoutInput{
		ExternalOrderID: "ORD-TRP-3",
		InvoiceNumber:   "INV-TRP-3",
		SchoolName:      "SMPN 1 Aksara",
		PlanName:        "Paket Tahunan",
		AmountIDR:       400000,
		PaymentChannel:  models.PaymentChannelVABNI,
	})
	assert.NoError(t, err)
	assert.Equal(t, "12345000999", out.VANumber)
	assert.Equal(t, "BNI", out.VABank)
	assert.Equal(t, "DEV-T12345-002", out.ExternalTransactionID)
}

func TestGateway_NewGatewayFromEnv(t *testing.T) {
	t.Setenv("PAYMENT_PROVIDER", "mock")
	t.Setenv("PAYMENT_MOCK_WEBHOOK_SECRET", "s1")
	t.Setenv("MIDTRANS_SERVER_KEY", "s2")
	t.Setenv("XENDIT_CALLBACK_TOKEN", "s3")
	t.Setenv("TRIPAY_PRIVATE_KEY", "s4")

	for _, p := range []string{"", "mock", "midtrans", "xendit", "tripay"} {
		gw, err := NewGatewayFromEnv(p)
		assert.NoError(t, err)
		if p == "" {
			assert.Equal(t, "mock", gw.Provider())
		} else {
			assert.Equal(t, p, gw.Provider())
		}
	}

	_, err := NewGatewayFromEnv("unknown_pg")
	assert.True(t, errors.Is(err, ErrUnsupportedProvider))
}

func TestGateway_XenditZeroPaidAmountAndEnvFallback(t *testing.T) {
	// F4-SEC-08: When paid_amount is explicitly 0, MUST report SettledAmountIDR == 0 (never fallback to amount).
	gw := &XenditGateway{
		SecretKey:     "xnd_secret",
		CallbackToken: "xnd-cb-sec08",
	}
	hdr := http.Header{}
	hdr.Set("X-Callback-Token", "xnd-cb-sec08")

	zeroPaidBody := []byte(`{"id":"xnd-zero-1","external_id":"ORD-XND-ZERO","status":"PAID","amount":400000,"paid_amount":0,"payment_channel":"BCA"}`)
	evt, err := gw.VerifyAndParseWebhook(hdr, zeroPaidBody)
	assert.NoError(t, err)
	assert.Equal(t, int64(0), evt.SettledAmountIDR)
	assert.Equal(t, models.PaymentStatusPaid, evt.Status)

	// When paid_amount is omitted (nil), falls back to amount
	omittedPaidBody := []byte(`{"id":"xnd-nil-1","external_id":"ORD-XND-NIL","status":"EXPIRED","amount":400000}`)
	evtNil, err := gw.VerifyAndParseWebhook(hdr, omittedPaidBody)
	assert.NoError(t, err)
	assert.Equal(t, int64(400000), evtNil.SettledAmountIDR)

	// F4-SEC-04: XENDIT_SECRET_KEY takes precedence; falls back to XENDIT_API_KEY when empty.
	t.Setenv("XENDIT_SECRET_KEY", "")
	t.Setenv("XENDIT_API_KEY", "xnd_fallback_api_key")
	fallbackGW, err := NewGatewayFromEnv(models.PaymentProviderXendit)
	assert.NoError(t, err)
	xFallback, ok := fallbackGW.(*XenditGateway)
	assert.True(t, ok)
	assert.Equal(t, "xnd_fallback_api_key", xFallback.SecretKey)

	t.Setenv("XENDIT_SECRET_KEY", "xnd_primary_secret_key")
	primaryGW, err := NewGatewayFromEnv(models.PaymentProviderXendit)
	assert.NoError(t, err)
	xPrimary, ok := primaryGW.(*XenditGateway)
	assert.True(t, ok)
	assert.Equal(t, "xnd_primary_secret_key", xPrimary.SecretKey)
}
