package api

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/payments"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func setupExpiredSchoolForPaymentTests(t *testing.T) (*fase2TestEnv, string, string, time.Time) {
	t.Helper()
	t.Setenv("ENV", "development")
	t.Setenv("APP_ENV", "")
	t.Setenv("GO_ENV", "")
	t.Setenv("PAYMENT_PROVIDER", "mock")
	t.Setenv("PAYMENT_MOCK_WEBHOOK_SECRET", "test-mock-webhook-secret-43")

	env := setupFase2TestEnv(t)
	planID := uuid.NewString()
	now := time.Now().UTC()
	pastExpiry := now.Add(-60 * 24 * time.Hour).Truncate(time.Second)
	pastGrace := pastExpiry.Add(30 * 24 * time.Hour)

	env.Store.seedRow("subscription_plans", map[string]driver.Value{
		"id":             planID,
		"code":           models.DefaultSubscriptionPlanCode,
		"name":           models.DefaultSubscriptionPlan,
		"duration_years": int64(1),
		"price_idr":      int64(400000),
		"is_active":      true,
		"description":    "Paket Tahunan Aksara Kelas",
		"created_at":     now,
		"updated_at":     now,
	})

	env.Store.mu.Lock()
	for _, row := range env.Store.tables["schools"] {
		if valStr(row["id"]) == env.IDs["schoolA"] {
			row["subscription_status"] = models.SubscriptionStatusExpired
			row["subscription_plan_id"] = planID
			row["subscription_plan"] = models.DefaultSubscriptionPlan
			row["subscription_expires_at"] = pastExpiry
			row["subscription_grace_until"] = pastGrace
		}
	}
	env.Store.mu.Unlock()

	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	return env, planID, adminTok, pastExpiry
}

func sendPublicWebhook(env *fase2TestEnv, provider string, rawBody []byte, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/payments/"+provider, bytes.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.RemoteAddr = "198.51.100.42:54321"
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	return w
}

func TestFase4_Payment_ExpiredSchoolSelfRenewAndCheckoutFlow(t *testing.T) {
	env, planID, adminTok, pastExpiry := setupExpiredSchoolForPaymentTests(t)

	// 1. Confirm normal write endpoint is blocked with 402 Payment Required while school is expired
	wBlocked := env.doJSON(http.MethodPost, "/api/v1/classes", adminTok, map[string]any{
		"name":        "VIII-A",
		"grade_level": 8,
	})
	assert.Equal(t, http.StatusPaymentRequired, wBlocked.Code)

	// 2. Confirm plans & school invoices are accessible while expired (NO subGuard!)
	wPlans := env.doJSON(http.MethodGet, "/api/v1/subscriptions/plans", adminTok, nil)
	assert.Equal(t, http.StatusOK, wPlans.Code)

	wInvs := env.doJSON(http.MethodGet, "/api/v1/schools/"+env.IDs["schoolA"]+"/invoices", adminTok, nil)
	assert.Equal(t, http.StatusOK, wInvs.Code)

	// 3. Expired school admin calls self-renew -> 201 Created, school stays expired!
	wRenew1 := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{
		"plan_id": planID,
	})
	if !assert.Equal(t, http.StatusCreated, wRenew1.Code, wRenew1.Body.String()) {
		t.FailNow()
	}
	var renewResp1 struct {
		Data   models.SubscriptionInvoice `json:"data"`
		Reused bool                       `json:"reused"`
	}
	assert.NoError(t, json.Unmarshal(wRenew1.Body.Bytes(), &renewResp1))
	assert.False(t, renewResp1.Reused)
	assert.Equal(t, models.SubscriptionInvoiceStatusUnpaid, renewResp1.Data.Status)
	assert.Equal(t, int64(400000), renewResp1.Data.AmountIDR)
	assert.NotEmpty(t, renewResp1.Data.ID)

	// Verify school was NOT prematurely extended
	var schoolAfterRenew models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&schoolAfterRenew).Error())
	assert.Equal(t, models.SubscriptionStatusExpired, schoolAfterRenew.SubscriptionStatus)
	assert.True(t, schoolAfterRenew.SubscriptionExpiresAt.Equal(pastExpiry))

	// 4. Repeat self-renew within 24h -> 200 OK idempotent reuse
	wRenew2 := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{
		"plan_id": planID,
	})
	assert.Equal(t, http.StatusOK, wRenew2.Code, wRenew2.Body.String())
	var renewResp2 struct {
		Data   models.SubscriptionInvoice `json:"data"`
		Reused bool                       `json:"reused"`
	}
	assert.NoError(t, json.Unmarshal(wRenew2.Body.Bytes(), &renewResp2))
	assert.True(t, renewResp2.Reused)
	assert.Equal(t, renewResp1.Data.ID, renewResp2.Data.ID)

	// 5. Initiate QRIS checkout -> 201 Created
	wQR1 := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+renewResp1.Data.ID+"/checkout", adminTok, map[string]any{
		"payment_channel": "qris",
	})
	if !assert.Equal(t, http.StatusCreated, wQR1.Code, wQR1.Body.String()) {
		t.FailNow()
	}
	var qrResp1 struct {
		Data   models.PaymentTransaction `json:"data"`
		Reused bool                      `json:"reused"`
	}
	assert.NoError(t, json.Unmarshal(wQR1.Body.Bytes(), &qrResp1))
	assert.False(t, qrResp1.Reused)
	assert.Equal(t, models.PaymentProviderMock, qrResp1.Data.Provider)
	assert.Equal(t, models.PaymentChannelQRIS, qrResp1.Data.PaymentChannel)
	assert.Equal(t, models.PaymentStatusPending, qrResp1.Data.Status)
	assert.NotEmpty(t, qrResp1.Data.QRString)
	assert.NotEmpty(t, qrResp1.Data.ExternalOrderID)

	// 6. Repeat QRIS checkout while active (>2m remaining) -> 200 OK reused
	wQR2 := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+renewResp1.Data.ID+"/checkout", adminTok, map[string]any{
		"payment_channel": "qris",
	})
	assert.Equal(t, http.StatusOK, wQR2.Code, wQR2.Body.String())
	var qrResp2 struct {
		Data   models.PaymentTransaction `json:"data"`
		Reused bool                      `json:"reused"`
	}
	assert.NoError(t, json.Unmarshal(wQR2.Body.Bytes(), &qrResp2))
	assert.True(t, qrResp2.Reused)
	assert.Equal(t, qrResp1.Data.ID, qrResp2.Data.ID)

	// 7. Initiate VA BCA checkout -> 201 Created with VA details
	wVA := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+renewResp1.Data.ID+"/checkout", adminTok, map[string]any{
		"payment_channel": "va_bca",
	})
	assert.Equal(t, http.StatusCreated, wVA.Code, wVA.Body.String())
	var vaResp struct {
		Data   models.PaymentTransaction `json:"data"`
		Reused bool                      `json:"reused"`
	}
	assert.NoError(t, json.Unmarshal(wVA.Body.Bytes(), &vaResp))
	assert.False(t, vaResp.Reused)
	assert.Equal(t, "BCA", vaResp.Data.VABank)
	assert.NotEmpty(t, vaResp.Data.VANumber)

	// 8. List invoice transactions for modal polling
	wTxs := env.doJSON(http.MethodGet, "/api/v1/subscriptions/invoices/"+renewResp1.Data.ID+"/transactions", adminTok, nil)
	assert.Equal(t, http.StatusOK, wTxs.Code, wTxs.Body.String())
	var listResp struct {
		Data   []models.PaymentTransaction `json:"data"`
		Latest *models.PaymentTransaction  `json:"latest"`
	}
	assert.NoError(t, json.Unmarshal(wTxs.Body.Bytes(), &listResp))
	assert.Len(t, listResp.Data, 2)
	assert.NotNil(t, listResp.Latest)
}

func TestFase4_Payment_RBACAndTenantIsolation(t *testing.T) {
	env, planID, adminATok, _ := setupExpiredSchoolForPaymentTests(t)

	// School A creates invoice
	wRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminATok, map[string]any{
		"plan_id": planID,
	})
	if !assert.Equal(t, http.StatusCreated, wRenew.Code) {
		t.FailNow()
	}
	var invResp struct {
		Data models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRenew.Body.Bytes(), &invResp))
	invID := invResp.Data.ID

	// Cross-school Admin B probing School A's invoice -> uniform 404
	adminBTok := env.jwtFor(t, env.IDs["adminB"], "admin.b", auth.RoleAdmin, env.IDs["schoolB"])
	wCrossCheckout := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invID+"/checkout", adminBTok, map[string]any{
		"payment_channel": "qris",
	})
	assert.Equal(t, http.StatusNotFound, wCrossCheckout.Code)

	wCrossTx := env.doJSON(http.MethodGet, "/api/v1/subscriptions/invoices/"+invID+"/transactions", adminBTok, nil)
	assert.Equal(t, http.StatusNotFound, wCrossTx.Code)

	// Cross-school Admin B passing School A's school_id on self-renew -> 404
	wCrossRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminBTok, map[string]any{
		"school_id": env.IDs["schoolA"],
	})
	assert.Equal(t, http.StatusNotFound, wCrossRenew.Code)

	// Non-admin roles (guru_mapel, siswa, orang_tua) -> 403 Forbidden
	nonAdmins := []struct {
		name string
		tok  string
	}{
		{"guru_mapel", env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])},
		{"siswa", env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])},
		{"orang_tua", env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])},
	}
	for _, tc := range nonAdmins {
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", tc.tok, map[string]any{}).Code, tc.name)
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invID+"/checkout", tc.tok, map[string]any{"payment_channel": "qris"}).Code, tc.name)
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/subscriptions/invoices/"+invID+"/transactions", tc.tok, nil).Code, tc.name)
	}
}

func TestFase4_Payment_SignedWebhookSettlementAndIdempotentReplay(t *testing.T) {
	env, planID, adminTok, _ := setupExpiredSchoolForPaymentTests(t)

	// 1. Self-renew + QRIS checkout
	wRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{"plan_id": planID})
	if !assert.Equal(t, http.StatusCreated, wRenew.Code) {
		t.FailNow()
	}
	var invResp struct {
		Data models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRenew.Body.Bytes(), &invResp))

	wCheckout := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invResp.Data.ID+"/checkout", adminTok, map[string]any{"payment_channel": "qris"})
	if !assert.Equal(t, http.StatusCreated, wCheckout.Code) {
		t.FailNow()
	}
	var txResp struct {
		Data models.PaymentTransaction `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCheckout.Body.Bytes(), &txResp))

	// 2. Signed mock webhook settles invoice & activates expired school
	webhookPayload, _ := json.Marshal(map[string]any{
		"event_id":          "evt-settle-001",
		"external_order_id": txResp.Data.ExternalOrderID,
		"transaction_id":    "MOCK-SETTLED-001",
		"status":            "paid",
		"amount_idr":        400000,
		"paid_at":           time.Now().UTC().Format(time.RFC3339),
	})
	sig := payments.SignMockWebhook("test-mock-webhook-secret-43", webhookPayload)
	wHook1 := sendPublicWebhook(env, "mock", webhookPayload, map[string]string{"X-Mock-Signature": sig})
	if !assert.Equal(t, http.StatusOK, wHook1.Code, wHook1.Body.String()) {
		t.FailNow()
	}
	var hookBody1 map[string]any
	assert.NoError(t, json.Unmarshal(wHook1.Body.Bytes(), &hookBody1))
	assert.Equal(t, "processed", hookBody1["status"])

	// Verify invoice marked paid
	var settledInv models.SubscriptionInvoice
	assert.NoError(t, env.DB.Where("id = ?", invResp.Data.ID).First(&settledInv).Error())
	assert.Equal(t, models.SubscriptionInvoiceStatusPaid, settledInv.Status)
	assert.NotNil(t, settledInv.PaidAt)
	assert.Equal(t, "MOCK QRIS", settledInv.PaymentMethod)

	// Verify school activated and extended by ~1 year
	var activeSchool models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&activeSchool).Error())
	assert.Equal(t, models.SubscriptionStatusActive, activeSchool.SubscriptionStatus)
	expectedApprox := time.Now().UTC().AddDate(1, 0, 0)
	diff := activeSchool.SubscriptionExpiresAt.Sub(expectedApprox)
	if diff < 0 {
		diff = -diff
	}
	assert.Less(t, diff, 5*time.Minute)
	assert.NotNil(t, activeSchool.SubscriptionGraceUntil)

	// Verify previously-402 write endpoint now succeeds (unlocked!)
	wUnblocked := env.doJSON(http.MethodPost, "/api/v1/classes", adminTok, map[string]any{
		"name":        "VIII-A",
		"grade_level": 8,
	})
	assert.NotEqual(t, http.StatusPaymentRequired, wUnblocked.Code)

	// Verify audit_logs recorded subscription_payment_settled
	auditRows := env.Store.rows("audit_logs")
	foundSettleAudit := false
	for _, r := range auditRows {
		if valStr(r["action"]) == "subscription_payment_settled" && valStr(r["entity_id"]) == invResp.Data.ID {
			foundSettleAudit = true
			break
		}
	}
	assert.True(t, foundSettleAudit, "expected subscription_payment_settled audit log")

	// Verify subscription_billing notification emitted to school admin
	notifRows := env.Store.rows("notifications")
	foundBillingNotif := false
	billingActionURL := ""
	for _, r := range notifRows {
		if valStr(r["category"]) == models.NotificationCategorySubscriptionBilling && valStr(r["recipient_user_id"]) == env.IDs["adminA"] {
			foundBillingNotif = true
			billingActionURL = valStr(r["action_url"])
			break
		}
	}
	assert.True(t, foundBillingNotif, "expected subscription_billing notification for school admin")
	assert.Equal(t, "/school-profile", billingActionURL)

	// 3. Replay exact webhook -> 200 already_processed WITHOUT double-extending!
	firstExpiry := activeSchool.SubscriptionExpiresAt
	wHook2 := sendPublicWebhook(env, "mock", webhookPayload, map[string]string{"X-Mock-Signature": sig})
	assert.Equal(t, http.StatusOK, wHook2.Code, wHook2.Body.String())
	var hookBody2 map[string]any
	assert.NoError(t, json.Unmarshal(wHook2.Body.Bytes(), &hookBody2))
	assert.Equal(t, "already_processed", hookBody2["status"])

	var schoolAfterReplay models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&schoolAfterReplay).Error())
	assert.True(t, schoolAfterReplay.SubscriptionExpiresAt.Equal(firstExpiry), "replay must NOT double-extend subscription_expires_at")

	// 4. Attempting checkout on already-paid invoice returns 409 Conflict
	wPaidCheckout := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invResp.Data.ID+"/checkout", adminTok, map[string]any{"payment_channel": "qris"})
	assert.Equal(t, http.StatusConflict, wPaidCheckout.Code)
}

func TestFase4_Payment_WebhookSecurityTamperedSignatureAmountAndProdBlock(t *testing.T) {
	env, planID, adminTok, _ := setupExpiredSchoolForPaymentTests(t)

	wRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{"plan_id": planID})
	if !assert.Equal(t, http.StatusCreated, wRenew.Code) {
		t.FailNow()
	}
	var invResp struct {
		Data models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRenew.Body.Bytes(), &invResp))

	wCheckout := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invResp.Data.ID+"/checkout", adminTok, map[string]any{"payment_channel": "qris"})
	if !assert.Equal(t, http.StatusCreated, wCheckout.Code) {
		t.FailNow()
	}
	var txResp struct {
		Data models.PaymentTransaction `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCheckout.Body.Bytes(), &txResp))

	// 1. Tampered signature -> 401 Unauthorized (never leak secret or expected sig)
	validPayload, _ := json.Marshal(map[string]any{
		"event_id":          "evt-bad-sig",
		"external_order_id": txResp.Data.ExternalOrderID,
		"status":            "paid",
		"amount_idr":        400000,
	})
	wBadSig := sendPublicWebhook(env, "mock", validPayload, map[string]string{
		"X-Mock-Signature": "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef",
	})
	assert.Equal(t, http.StatusUnauthorized, wBadSig.Code)
	assert.NotContains(t, wBadSig.Body.String(), "test-mock-webhook-secret-43")

	// 2. Tampered amount -> 422 Unprocessable Entity + audit_logs mismatch entry
	tamperedAmountPayload, _ := json.Marshal(map[string]any{
		"event_id":          "evt-bad-amt",
		"external_order_id": txResp.Data.ExternalOrderID,
		"status":            "paid",
		"amount_idr":        1000, // tampered! expected 400000
	})
	sigTampered := payments.SignMockWebhook("test-mock-webhook-secret-43", tamperedAmountPayload)
	wBadAmt := sendPublicWebhook(env, "mock", tamperedAmountPayload, map[string]string{"X-Mock-Signature": sigTampered})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadAmt.Code, wBadAmt.Body.String())

	// Verify school stayed expired and invoice stayed unpaid
	var stillExpired models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&stillExpired).Error())
	assert.Equal(t, models.SubscriptionStatusExpired, stillExpired.SubscriptionStatus)

	foundMismatchAudit := false
	for _, r := range env.Store.rows("audit_logs") {
		if valStr(r["action"]) == "subscription_payment_amount_mismatch" && valStr(r["entity_id"]) == txResp.Data.ID {
			foundMismatchAudit = true
			break
		}
	}
	assert.True(t, foundMismatchAudit, "expected subscription_payment_amount_mismatch audit log")

	// 3. Oversized payload (> 1 MiB) -> 413 Request Entity Too Large
	oversized := []byte(`{"pad":"` + strings.Repeat("a", (1<<20)+128) + `"}`)
	wTooLarge := sendPublicWebhook(env, "mock", oversized, map[string]string{"X-Mock-Signature": "abc"})
	assert.Equal(t, http.StatusRequestEntityTooLarge, wTooLarge.Code)

	// 4. Hard rule: provider=mock returns 403 Forbidden when ENV=production
	t.Setenv("ENV", "production")
	wProdEnv := sendPublicWebhook(env, "mock", validPayload, map[string]string{
		"X-Mock-Signature": payments.SignMockWebhook("test-mock-webhook-secret-43", validPayload),
	})
	assert.Equal(t, http.StatusForbidden, wProdEnv.Code)
	t.Setenv("ENV", "development")

	// 5. Hard rule: provider=mock returns 403 Forbidden when gin.Mode() == gin.ReleaseMode
	gin.SetMode(gin.ReleaseMode)
	defer gin.SetMode(gin.TestMode)
	wReleaseMode := sendPublicWebhook(env, "mock", validPayload, map[string]string{
		"X-Mock-Signature": payments.SignMockWebhook("test-mock-webhook-secret-43", validPayload),
	})
	assert.Equal(t, http.StatusForbidden, wReleaseMode.Code)
}

func TestFase4_Payment_ConcurrentWebhookRace(t *testing.T) {
	env, planID, adminTok, _ := setupExpiredSchoolForPaymentTests(t)

	wRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{"plan_id": planID})
	if !assert.Equal(t, http.StatusCreated, wRenew.Code) {
		t.FailNow()
	}
	var invResp struct {
		Data models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRenew.Body.Bytes(), &invResp))

	wCheckout := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invResp.Data.ID+"/checkout", adminTok, map[string]any{"payment_channel": "va_bni"})
	if !assert.Equal(t, http.StatusCreated, wCheckout.Code) {
		t.FailNow()
	}
	var txResp struct {
		Data models.PaymentTransaction `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCheckout.Body.Bytes(), &txResp))

	webhookPayload, _ := json.Marshal(map[string]any{
		"event_id":          "evt-race-001",
		"external_order_id": txResp.Data.ExternalOrderID,
		"transaction_id":    "MOCK-RACE-001",
		"status":            "paid",
		"amount_idr":        400000,
	})
	sig := payments.SignMockWebhook("test-mock-webhook-secret-43", webhookPayload)

	const workers = 4
	statuses := make([]string, workers)
	codes := make([]int, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		idx := i
		go func() {
			defer wg.Done()
			<-start
			w := sendPublicWebhook(env, "mock", webhookPayload, map[string]string{"X-Mock-Signature": sig})
			codes[idx] = w.Code
			var resp map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err == nil {
				if s, ok := resp["status"].(string); ok {
					statuses[idx] = s
				}
			}
		}()
	}
	close(start)
	wg.Wait()

	processedCount := 0
	alreadyCount := 0
	for i := 0; i < workers; i++ {
		assert.Equal(t, http.StatusOK, codes[i])
		switch statuses[i] {
		case "processed":
			processedCount++
		case "already_processed":
			alreadyCount++
		}
	}
	assert.Equal(t, 1, processedCount, "exactly one concurrent webhook must settle")
	assert.Equal(t, workers-1, alreadyCount, "remaining concurrent webhooks must report already_processed")

	// Confirm school extended by 1 year (NOT 2+ years)
	var school models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&school).Error())
	assert.Equal(t, models.SubscriptionStatusActive, school.SubscriptionStatus)
	expectedMax := time.Now().UTC().AddDate(1, 0, 2)
	assert.True(t, school.SubscriptionExpiresAt.Before(expectedMax), "must never double-extend under concurrency")

	// Confirm exactly one subscription_payment_settled audit log
	settleAudits := 0
	for _, r := range env.Store.rows("audit_logs") {
		if valStr(r["action"]) == "subscription_payment_settled" && valStr(r["entity_id"]) == invResp.Data.ID {
			settleAudits++
		}
	}
	assert.Equal(t, 1, settleAudits)
}

func TestFase4_Payment_VoidInvoiceDelayedWebhookConflict(t *testing.T) {
	env, planID, adminTok, pastExpiry := setupExpiredSchoolForPaymentTests(t)
	superTok := env.jwtFor(t, uuid.NewString(), "superadmin", auth.RoleSuperAdmin, "")

	// 1. Create unpaid invoice and initiate checkout
	wRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{"plan_id": planID})
	if !assert.Equal(t, http.StatusCreated, wRenew.Code, wRenew.Body.String()) {
		t.FailNow()
	}
	var invResp struct {
		Data models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRenew.Body.Bytes(), &invResp))

	wCheckout := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/"+invResp.Data.ID+"/checkout", adminTok, map[string]any{"payment_channel": "qris"})
	if !assert.Equal(t, http.StatusCreated, wCheckout.Code, wCheckout.Body.String()) {
		t.FailNow()
	}
	var txResp struct {
		Data models.PaymentTransaction `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCheckout.Body.Bytes(), &txResp))

	// 2. Super admin voids the invoice before the delayed payment webhook arrives
	wVoid := env.doJSON(http.MethodPut, "/api/v1/subscription-invoices/"+invResp.Data.ID+"/void", superTok, map[string]any{
		"reason": "dibatalkan sebelum pembayaran masuk",
	})
	if !assert.Equal(t, http.StatusOK, wVoid.Code, wVoid.Body.String()) {
		t.FailNow()
	}

	// 3. Delayed valid signed paid webhook arrives -> MUST return 409 Conflict
	paidPayload, _ := json.Marshal(map[string]any{
		"event_id":          "evt-void-delayed-001",
		"external_order_id": txResp.Data.ExternalOrderID,
		"transaction_id":    "MOCK-VOID-001",
		"status":            "paid",
		"amount_idr":        400000,
		"paid_at":           time.Now().UTC().Format(time.RFC3339),
	})
	sig := payments.SignMockWebhook("test-mock-webhook-secret-43", paidPayload)
	wWebhook := sendPublicWebhook(env, "mock", paidPayload, map[string]string{"X-Mock-Signature": sig})
	assert.Equal(t, http.StatusConflict, wWebhook.Code, wWebhook.Body.String())
	assert.Contains(t, wWebhook.Body.String(), "invoice is void; manual refund reconciliation required")

	// 4. Invoice MUST remain void (never overwritten to paid)
	var invAfter models.SubscriptionInvoice
	assert.NoError(t, env.DB.Where("id = ?", invResp.Data.ID).First(&invAfter).Error())
	assert.Equal(t, models.SubscriptionInvoiceStatusVoid, invAfter.Status)
	assert.Nil(t, invAfter.PaidAt)

	// 5. School MUST remain expired with unchanged expiry
	var schoolAfter models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&schoolAfter).Error())
	assert.Equal(t, models.SubscriptionStatusExpired, schoolAfter.SubscriptionStatus)
	assert.True(t, schoolAfter.SubscriptionExpiresAt.Equal(pastExpiry))

	// 6. Payment transaction rollback check (must not be left in paid status)
	var ptxAfter models.PaymentTransaction
	assert.NoError(t, env.DB.Where("id = ?", txResp.Data.ID).First(&ptxAfter).Error())
	assert.NotEqual(t, models.PaymentStatusPaid, ptxAfter.Status)

	// 7. Immutable audit_logs entry MUST record void-invoice payment for manual refund reconciliation
	foundVoidAudit := false
	for _, r := range env.Store.rows("audit_logs") {
		if valStr(r["action"]) == "subscription_payment_received_for_void_invoice" && valStr(r["entity_id"]) == invResp.Data.ID {
			assert.Equal(t, "webhook:mock", valStr(r["actor"]))
			afterJSON := valStr(r["after_json"])
			assert.Contains(t, afterJSON, invResp.Data.ID)
			assert.Contains(t, afterJSON, txResp.Data.ExternalOrderID)
			assert.Contains(t, afterJSON, `"amount_idr":400000`)
			foundVoidAudit = true
			break
		}
	}
	assert.True(t, foundVoidAudit, "expected subscription_payment_received_for_void_invoice audit log")
}

func TestFase4_Payment_XenditZeroPaidAmountRejected422(t *testing.T) {
	env, planID, adminTok, pastExpiry := setupExpiredSchoolForPaymentTests(t)
	t.Setenv("XENDIT_CALLBACK_TOKEN", "xnd-cb-token-sec08")

	wRenew := env.doJSON(http.MethodPost, "/api/v1/subscriptions/invoices/self-renew", adminTok, map[string]any{"plan_id": planID})
	if !assert.Equal(t, http.StatusCreated, wRenew.Code, wRenew.Body.String()) {
		t.FailNow()
	}
	var invResp struct {
		Data models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRenew.Body.Bytes(), &invResp))

	// Seed a pending Xendit transaction expecting 400000 IDR
	now := time.Now().UTC()
	extOrderID := "AK-XND-ZERO-001"
	txID := uuid.NewString()
	env.Store.seedRow("payment_transactions", map[string]driver.Value{
		"id":                txID,
		"school_id":         env.IDs["schoolA"],
		"invoice_id":        invResp.Data.ID,
		"provider":          models.PaymentProviderXendit,
		"payment_channel":   models.PaymentChannelVABCA,
		"external_order_id": extOrderID,
		"amount_idr":        int64(400000),
		"status":            models.PaymentStatusPending,
		"expires_at":        now.Add(24 * time.Hour),
		"created_at":        now,
		"updated_at":        now,
	})

	// Xendit webhook with paid_amount: 0 and amount: 400000 MUST yield SettledAmountIDR=0 -> 422 mismatch
	zeroPaidBody := []byte(`{"id":"xnd-inv-zero-1","external_id":"` + extOrderID + `","status":"PAID","amount":400000,"paid_amount":0,"payment_channel":"BCA"}`)
	w := sendPublicWebhook(env, "xendit", zeroPaidBody, map[string]string{
		"X-Callback-Token": "xnd-cb-token-sec08",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())

	var schoolAfter models.School
	assert.NoError(t, env.DB.Where("id = ?", env.IDs["schoolA"]).First(&schoolAfter).Error())
	assert.Equal(t, models.SubscriptionStatusExpired, schoolAfter.SubscriptionStatus)
	assert.True(t, schoolAfter.SubscriptionExpiresAt.Equal(pastExpiry))
}
