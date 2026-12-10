package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	"golang-rest-api-template/pkg/models"
)

var nonAlnumRe = regexp.MustCompile(`[^A-Z0-9]+`)

type subscriptionInvoiceMeta struct {
	InvoiceNumber string
	IssuedAt      time.Time
	Amount        int64
	Plan          string
	Description   string
	Issuer        string
	PeriodStart   *time.Time
	ValidUntil    time.Time
	Status        string
	PaymentMethod string
	Notes         string
	PaidAt        *time.Time
}

func generateSubscriptionInvoiceNumber(school models.School, issuedAt time.Time) string {
	ref := strings.ToUpper(strings.TrimSpace(school.NPSN))
	if ref == "" {
		ref = strings.ToUpper(strings.TrimSpace(school.Code))
	}
	if ref == "" {
		ref = strings.ToUpper(strings.ReplaceAll(school.ID, "-", ""))
		if len(ref) > 8 {
			ref = ref[:8]
		}
	}
	ref = nonAlnumRe.ReplaceAllString(ref, "")
	if ref == "" {
		ref = "SCHOOL"
	}
	if len(ref) > 12 {
		ref = ref[:12]
	}
	return fmt.Sprintf("INV-ERAPOR-%s-%s", issuedAt.Format("20060102"), ref)
}

func formatRupiah(amount int64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	s := strconv.FormatInt(amount, 10)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	formatted := "Rp " + strings.Join(parts, ".") + ",-"
	if neg {
		return "-" + formatted
	}
	return formatted
}

var terbilangUnits = []string{
	"", "Satu", "Dua", "Tiga", "Empat", "Lima", "Enam", "Tujuh", "Delapan", "Sembilan", "Sepuluh", "Sebelas",
}

func terbilangWords(n int64) string {
	if n == 0 {
		return ""
	}
	if n < 0 {
		return "Minus " + terbilangWords(-n)
	}
	switch {
	case n < 12:
		return terbilangUnits[n]
	case n < 20:
		return terbilangWords(n-10) + " Belas"
	case n < 100:
		res := terbilangWords(n/10) + " Puluh"
		if rem := n % 10; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	case n < 200:
		res := "Seratus"
		if rem := n - 100; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	case n < 1000:
		res := terbilangWords(n/100) + " Ratus"
		if rem := n % 100; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	case n < 2000:
		res := "Seribu"
		if rem := n - 1000; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	case n < 1000000:
		res := terbilangWords(n/1000) + " Ribu"
		if rem := n % 1000; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	case n < 1000000000:
		res := terbilangWords(n/1000000) + " Juta"
		if rem := n % 1000000; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	case n < 1000000000000:
		res := terbilangWords(n/1000000000) + " Miliar"
		if rem := n % 1000000000; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	default:
		res := terbilangWords(n/1000000000000) + " Triliun"
		if rem := n % 1000000000000; rem > 0 {
			res += " " + terbilangWords(rem)
		}
		return res
	}
}

func terbilangRupiah(amount int64) string {
	if amount == 0 {
		return "Nol Rupiah"
	}
	return strings.TrimSpace(terbilangWords(amount)) + " Rupiah"
}

func invoiceStatusPresentation(status string) (title string, badge string, r, g, b int) {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case models.SubscriptionInvoiceStatusUnpaid:
		return "INVOICE TAGIHAN PEMBAYARAN", "BELUM LUNAS", 180, 83, 9
	case models.SubscriptionInvoiceStatusVoid:
		return "INVOICE DIBATALKAN (VOID)", "DIBATALKAN", 185, 28, 28
	default:
		return "KWITANSI / INVOICE PEMBAYARAN", "LUNAS", 18, 115, 62
	}
}

func buildSubscriptionInvoicePDF(school models.School, meta subscriptionInvoiceMeta) (*gofpdf.Fpdf, error) {
	if meta.IssuedAt.IsZero() {
		meta.IssuedAt = subscriptionNow()
	}
	if meta.Amount < 0 {
		meta.Amount = 0
	}
	if strings.TrimSpace(meta.Plan) == "" {
		meta.Plan = strings.TrimSpace(school.SubscriptionPlan)
		if meta.Plan == "" {
			meta.Plan = models.DefaultSubscriptionPlan
		}
	}
	if strings.TrimSpace(meta.InvoiceNumber) == "" {
		meta.InvoiceNumber = generateSubscriptionInvoiceNumber(school, meta.IssuedAt)
	}
	if strings.TrimSpace(meta.Issuer) == "" {
		meta.Issuer = "Pengelola E-Rapor TK"
	}
	validUntil := meta.ValidUntil
	if validUntil.IsZero() {
		validUntil = school.SubscriptionExpiresAt
	}
	if strings.TrimSpace(meta.Description) == "" {
		if meta.PeriodStart != nil && !meta.PeriodStart.IsZero() && !validUntil.IsZero() {
			meta.Description = fmt.Sprintf(
				"Pembayaran Langganan Aplikasi E-Rapor TK (%s) periode %s s.d. %s",
				meta.Plan,
				formatIndoDate(*meta.PeriodStart),
				formatIndoDate(validUntil),
			)
		} else if !validUntil.IsZero() {
			meta.Description = fmt.Sprintf(
				"Pembayaran Langganan Tahunan Aplikasi E-Rapor TK (%s) masa aktif sampai dengan %s",
				meta.Plan,
				formatIndoDate(validUntil),
			)
		} else {
			meta.Description = fmt.Sprintf("Pembayaran Langganan Tahunan Aplikasi E-Rapor TK (%s)", meta.Plan)
		}
	}

	headerTitle, statusBadge, sr, sg, sb := invoiceStatusPresentation(meta.Status)

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(18, 18, 18)
	pdf.SetAutoPageBreak(true, 18)
	pdf.AddPage()

	// Outer SPJ document border
	pdf.SetDrawColor(30, 58, 95)
	pdf.SetLineWidth(0.6)
	pdf.Rect(14, 14, 182, 269, "D")

	// Header banner
	pdf.SetFillColor(24, 58, 98)
	pdf.Rect(18, 18, 174, 24, "F")
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 16)
	pdf.SetXY(22, 22)
	pdf.CellFormat(166, 8, headerTitle, "", 1, "C", false, 0, "")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.SetX(22)
	pdf.CellFormat(166, 6, "LAYANAN APLIKASI E-RAPOR TK - KURIKULUM MERDEKA FASE PONDASI", "", 1, "C", false, 0, "")

	pdf.SetTextColor(20, 20, 20)
	pdf.SetY(48)

	// Metadata row
	metaBoxHeight := 18.0
	hasExtraMeta := strings.TrimSpace(meta.PaymentMethod) != "" || (meta.PaidAt != nil && !meta.PaidAt.IsZero())
	if hasExtraMeta {
		metaBoxHeight = 24.0
	}
	pdf.SetFillColor(243, 246, 250)
	pdf.SetDrawColor(200, 210, 222)
	pdf.SetLineWidth(0.25)
	pdf.Rect(18, 46, 174, metaBoxHeight, "DF")

	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.SetXY(22, 49)
	pdf.CellFormat(32, 5.5, "No. Invoice", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.CellFormat(78, 5.5, ": "+meta.InvoiceNumber, "", 0, "L", false, 0, "")

	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.CellFormat(20, 5.5, "Status", "", 0, "L", false, 0, "")
	pdf.SetTextColor(sr, sg, sb)
	pdf.CellFormat(36, 5.5, ": "+statusBadge, "", 1, "L", false, 0, "")

	pdf.SetTextColor(20, 20, 20)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.SetX(22)
	pdf.CellFormat(32, 5.5, "Tanggal Terbit", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.CellFormat(78, 5.5, ": "+formatIndoDate(meta.IssuedAt), "", 0, "L", false, 0, "")

	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.CellFormat(20, 5.5, "Paket", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.CellFormat(36, 5.5, ": "+meta.Plan, "", 1, "L", false, 0, "")

	if hasExtraMeta {
		pdf.SetFont("Helvetica", "B", 9.5)
		pdf.SetX(22)
		methodVal := strings.TrimSpace(meta.PaymentMethod)
		if methodVal == "" {
			methodVal = "-"
		}
		pdf.CellFormat(32, 5.5, "Metode Bayar", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9.5)
		pdf.CellFormat(78, 5.5, ": "+methodVal, "", 0, "L", false, 0, "")

		pdf.SetFont("Helvetica", "B", 9.5)
		pdf.CellFormat(20, 5.5, "Tgl Lunas", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9.5)
		paidStr := "-"
		if meta.PaidAt != nil && !meta.PaidAt.IsZero() {
			paidStr = formatIndoDate(*meta.PaidAt)
		}
		pdf.CellFormat(36, 5.5, ": "+paidStr, "", 1, "L", false, 0, "")
	}

	// Formal Kwitansi body
	pdf.SetY(46 + metaBoxHeight + 8)
	payer := strings.TrimSpace(school.Name)
	if payer == "" {
		payer = "Sekolah Pelanggan"
	}
	if npsn := strings.TrimSpace(school.NPSN); npsn != "" {
		payer += fmt.Sprintf(" (NPSN: %s)", npsn)
	} else if nsm := strings.TrimSpace(school.NSM); nsm != "" {
		payer += fmt.Sprintf(" (NSM: %s)", nsm)
	}
	schoolAddress := strings.TrimSpace(school.Address)
	if kab := strings.TrimSpace(school.Kabupaten); kab != "" {
		if schoolAddress != "" {
			schoolAddress += ", " + kab
		} else {
			schoolAddress = kab
		}
	}

	writeField := func(label, value string, boldValue bool) {
		y := pdf.GetY()
		pdf.SetXY(20, y)
		pdf.SetFont("Helvetica", "B", 10)
		pdf.CellFormat(42, 7, label, "", 0, "L", false, 0, "")
		pdf.CellFormat(4, 7, ":", "", 0, "C", false, 0, "")
		if boldValue {
			pdf.SetFont("Helvetica", "B", 10)
		} else {
			pdf.SetFont("Helvetica", "", 10)
		}
		pdf.MultiCell(124, 7, value, "", "L", false)
		pdf.Ln(2)
	}

	payerLabel := "Telah terima dari"
	if strings.EqualFold(strings.TrimSpace(meta.Status), models.SubscriptionInvoiceStatusUnpaid) {
		payerLabel = "Ditagihkan kepada"
	}
	writeField(payerLabel, payer, true)
	if schoolAddress != "" {
		writeField("Alamat Sekolah", schoolAddress, false)
	}

	// Highlighted Terbilang box
	terbilang := "# " + terbilangRupiah(meta.Amount) + " #"
	yTerbilang := pdf.GetY()
	pdf.SetXY(20, yTerbilang)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(42, 8, "Uang sejumlah", "", 0, "L", false, 0, "")
	pdf.CellFormat(4, 8, ":", "", 0, "C", false, 0, "")
	pdf.SetFillColor(238, 245, 255)
	pdf.SetDrawColor(160, 185, 215)
	pdf.SetFont("Helvetica", "BI", 10.5)
	pdf.MultiCell(124, 8, terbilang, "1", "L", true)
	pdf.Ln(4)

	writeField("Untuk pembayaran", meta.Description, false)
	if strings.TrimSpace(meta.Notes) != "" {
		writeField("Catatan", strings.TrimSpace(meta.Notes), false)
	}

	// Itemized SPJ table
	pdf.Ln(4)
	pdf.SetFillColor(24, 58, 98)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.SetX(20)
	pdf.CellFormat(12, 8, "No", "1", 0, "C", true, 0, "")
	pdf.CellFormat(84, 8, "Uraian Layanan", "1", 0, "L", true, 0, "")
	pdf.CellFormat(38, 8, "Masa Aktif", "1", 0, "C", true, 0, "")
	pdf.CellFormat(36, 8, "Nominal", "1", 1, "R", true, 0, "")

	pdf.SetTextColor(20, 20, 20)
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.SetDrawColor(190, 200, 212)
	validStr := "-"
	if !validUntil.IsZero() {
		validStr = "s.d. " + formatIndoDate(validUntil)
	}
	pdf.SetX(20)
	pdf.CellFormat(12, 10, "1", "1", 0, "C", false, 0, "")
	pdf.CellFormat(84, 10, "Langganan E-Rapor TK - "+meta.Plan, "1", 0, "L", false, 0, "")
	pdf.CellFormat(38, 10, validStr, "1", 0, "C", false, 0, "")
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.CellFormat(36, 10, formatRupiah(meta.Amount), "1", 1, "R", false, 0, "")

	// Total row
	pdf.SetFillColor(243, 246, 250)
	pdf.SetX(20)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(134, 9, "TOTAL PEMBAYARAN", "1", 0, "R", true, 0, "")
	pdf.CellFormat(36, 9, formatRupiah(meta.Amount), "1", 1, "R", true, 0, "")

	// Nominal highlight & Signature block
	pdf.Ln(12)
	yFooter := pdf.GetY()

	// Left: Nominal box + SPJ verification note
	pdf.SetFillColor(243, 246, 250)
	pdf.SetDrawColor(24, 58, 98)
	pdf.SetLineWidth(0.5)
	pdf.Rect(20, yFooter, 72, 16, "DF")
	pdf.SetXY(23, yFooter+2)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(80, 90, 105)
	pdf.CellFormat(66, 4.5, "Nominal Pembayaran:", "", 1, "L", false, 0, "")
	pdf.SetX(23)
	pdf.SetFont("Helvetica", "B", 13)
	pdf.SetTextColor(24, 58, 98)
	pdf.CellFormat(66, 8, formatRupiah(meta.Amount), "", 1, "L", false, 0, "")

	pdf.SetTextColor(90, 90, 90)
	pdf.SetFont("Helvetica", "I", 8.5)
	pdf.SetXY(20, yFooter+20)
	pdf.MultiCell(78, 4.5, "Dokumen kwitansi/invoice ini diterbitkan secara elektronik dan sah sebagai bukti pertanggungjawaban (SPJ) pembayaran langganan aplikasi E-Rapor TK.", "", "L", false)

	// Right: Signature block
	pdf.SetTextColor(20, 20, 20)
	pdf.SetFont("Helvetica", "", 10)
	pdf.SetXY(118, yFooter)
	pdf.CellFormat(72, 6, formatIndoDate(meta.IssuedAt), "", 1, "C", false, 0, "")
	pdf.SetX(118)
	pdf.CellFormat(72, 6, "Penerima,", "", 1, "C", false, 0, "")

	pdf.Ln(18)
	pdf.SetX(118)
	pdf.SetFont("Helvetica", "B", 10.5)
	pdf.CellFormat(72, 6, meta.Issuer, "", 1, "C", false, 0, "")
	pdf.SetDrawColor(60, 60, 60)
	pdf.SetLineWidth(0.3)
	lineY := pdf.GetY()
	pdf.Line(128, lineY, 180, lineY)
	pdf.SetX(118)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(90, 90, 90)
	pdf.CellFormat(72, 5, "Layanan Resmi E-Rapor TK", "", 1, "C", false, 0, "")

	if err := pdf.Error(); err != nil {
		return nil, err
	}
	return pdf, nil
}

func renderSubscriptionInvoicePDF(c *gin.Context, school models.School, meta subscriptionInvoiceMeta) {
	pdf, err := buildSubscriptionInvoicePDF(school, meta)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate invoice pdf"})
		return
	}

	filename := fmt.Sprintf("kwitansi_%s.pdf", strings.ReplaceAll(meta.InvoiceNumber, " ", "_"))
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_ = pdf.Output(c.Writer)
}

// PrintSubscriptionInvoicePDF godoc
// @Summary Download formal A4 SPJ Kwitansi / Invoice PDF for school subscription
// @Description Backward-compatible endpoint: uses the school's latest non-void subscription invoice snapshot when available, or falls back to the school's active plan / default DB plan (super admin only)
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce application/pdf
// @Param id path string true "School ID"
// @Param amount query int false "Override nominal pembayaran (Rp)"
// @Param invoice_number query string false "Custom invoice number"
// @Success 200 {file} binary
// @Router /schools/{id}/invoice-pdf [get]
func (r *schoolRepository) PrintSubscriptionInvoicePDF(c *gin.Context) {
	schoolIDParam := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(schoolIDParam) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid school id"})
		return
	}

	var school models.School
	if err := whereByIDOrUUID(r.DB, schoolIDParam, nil).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	now := subscriptionNow()
	syncSchoolSubscriptionStatus(r.DB, &school, now)

	var overrideAmount *int64
	if rawAmount := strings.TrimSpace(c.Query("amount")); rawAmount != "" {
		parsed, err := strconv.ParseInt(rawAmount, 10, 64)
		if err != nil || parsed <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid amount parameter"})
			return
		}
		overrideAmount = &parsed
	}

	// Prefer latest non-void invoice snapshot when present
	latestInv := findLatestNonVoidInvoice(r.DB, school.ID)

	var meta subscriptionInvoiceMeta
	if latestInv != nil {
		periodStart := latestInv.PeriodStart
		meta = subscriptionInvoiceMeta{
			InvoiceNumber: latestInv.InvoiceNumber,
			IssuedAt:      latestInv.IssuedAt,
			Amount:        latestInv.AmountIDR,
			Plan:          latestInv.PlanNameSnapshot,
			PeriodStart:   &periodStart,
			ValidUntil:    latestInv.PeriodEnd,
			Status:        latestInv.Status,
			PaymentMethod: latestInv.PaymentMethod,
			Notes:         latestInv.Notes,
			PaidAt:        latestInv.PaidAt,
		}
	} else {
		plan := resolveFallbackSubscriptionPlan(r.DB, school)
		meta = subscriptionInvoiceMeta{
			InvoiceNumber: generateSubscriptionInvoiceNumber(school, now),
			IssuedAt:      now,
			Amount:        plan.PriceIDR,
			Plan:          plan.Name,
			ValidUntil:    school.SubscriptionExpiresAt,
			Status:        models.SubscriptionInvoiceStatusPaid,
		}
	}

	if overrideAmount != nil {
		meta.Amount = *overrideAmount
	}
	if rawDate := strings.TrimSpace(c.Query("date")); rawDate != "" {
		if parsed, err := time.Parse("2006-01-02", rawDate); err == nil {
			meta.IssuedAt = parsed
		}
	}
	if customInv := sanitizeMasterText(c.Query("invoice_number")); customInv != "" {
		meta.InvoiceNumber = customInv
	}
	if customPlan := sanitizeMasterText(c.Query("plan")); customPlan != "" {
		meta.Plan = customPlan
	}
	if customDesc := sanitizeMasterText(c.Query("description")); customDesc != "" {
		meta.Description = customDesc
	}
	if customIssuer := sanitizeMasterText(c.Query("issuer")); customIssuer != "" {
		meta.Issuer = customIssuer
	}

	renderSubscriptionInvoicePDF(c, school, meta)
}
