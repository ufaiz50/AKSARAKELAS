package api

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gin-gonic/gin"
	_ "golang.org/x/image/webp"
)

const (
	docxContentType         = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	docxPageWidthDxa        = 11906 // A4 width (210mm)
	docxPageHeightDxa       = 16838 // A4 height (297mm)
	docxMarginDxa           = 567   // 10mm margin
	docxContentWidthDxa     = 10770 // ~190mm printable width (3 * 3590 = 10770; 2 * 5385 = 10770)
	docxWatermarkBoxEMU     = 3060000 // 85mm in EMU (85 * 36000)
	docxWatermarkMaxPx      = 1000
	docxWatermarkOpacity    = 0.12
	docxMaxLocalImgBytes    = 20 << 20
	docxMaxBase64InputBytes = ((docxMaxLocalImgBytes + 2) / 3) * 4
	docxMaxImageDimPx       = 8192
	docxMaxImagePixels      = int64(25_000_000)
)

// PrintReportCardStudentDOCX exports a per-student report card as a Word (.docx)
// document using the exact same reportView (including finalized snapshots and
// live report_watermark_enabled flag) as PrintReportCardStudentPDF.
func (r *reportRepository) PrintReportCardStudentDOCX(c *gin.Context) {
	studentID := c.Param("student_id")
	view, status, err := r.buildReportView(studentID, c)
	if err != nil {
		if status == 0 {
			status = http.StatusInternalServerError
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	docxBytes, err := renderStudentReportDOCX(&view)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render report docx"})
		return
	}

	safeName := sanitizeDOCXFilenamePart(view.StudentName, "siswa")
	safeYear := sanitizeDOCXFilenamePart(strings.ReplaceAll(view.AcademicYear, "/", "-"), "tahun")
	filename := fmt.Sprintf("rapor_siswa_%s_s%d_%s.docx", safeName, view.Semester, safeYear)

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, docxContentType, docxBytes)
}

func sanitizeDOCXFilenamePart(raw, fallback string) string {
	var b strings.Builder
	lastUnderscore := false
	for _, r := range strings.TrimSpace(raw) {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case r == '"' || r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '<' || r == '>' || r == '|' || r == ';':
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
		case unicode.IsSpace(r) || r == '_':
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
		default:
			b.WriteRune(r)
			lastUnderscore = false
		}
	}
	cleaned := strings.Trim(b.String(), "_.")
	if cleaned == "" {
		return fallback
	}
	runes := []rune(cleaned)
	if len(runes) > 64 {
		cleaned = strings.TrimRight(string(runes[:64]), "_.")
		if cleaned == "" {
			return fallback
		}
	}
	return cleaned
}

// docxXMLEscape strictly escapes text for XML 1.0 and strips invalid control
// characters (< 0x20 except \t, \n, \r, surrogate codepoints, 0xFFFE, 0xFFFF).
func docxXMLEscape(s string) string {
	s = strings.ToValidUTF8(s, "")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isValidXML10Rune(r) {
			continue
		}
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isValidXML10Rune(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		(r >= 0x20 && r <= 0xD7FF) ||
		(r >= 0xE000 && r <= 0xFFFD) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

// allowedUploadDirs returns the cleaned absolute directories permitted for
// reading local school logos and student evidence photos.
func allowedUploadDirs() []string {
	candidates := make([]string, 0, 3)
	if envDir := strings.TrimSpace(os.Getenv("UPLOAD_DIR")); envDir != "" {
		candidates = append(candidates, envDir)
	}
	candidates = append(candidates, filepath.Join("data", "uploads"), "uploads")

	seen := make(map[string]bool, len(candidates))
	dirs := make([]string, 0, len(candidates))
	for _, dir := range candidates {
		abs, err := filepath.Abs(filepath.Clean(dir))
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		dirs = append(dirs, abs)
	}
	return dirs
}

func isPathWithinBase(baseDir, targetPath string) bool {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return false
	}
	if rel == "." {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

// readSafeLocalImageBytes reads a local image file only if it contains no '..'
// traversal segments and resolves inside an allowed upload/data directory.
func readSafeLocalImageBytes(rawPath string) ([]byte, bool) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return nil, false
	}
	normalized := strings.ReplaceAll(trimmed, "\\", "/")
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return nil, false
		}
	}

	bases := allowedUploadDirs()
	if len(bases) == 0 {
		return nil, false
	}

	var candidates []string
	if filepath.IsAbs(filepath.FromSlash(normalized)) {
		candidates = append(candidates, filepath.Clean(filepath.FromSlash(normalized)))
	} else {
		cleanRel := filepath.Clean(filepath.FromSlash(normalized))
		if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
			return nil, false
		}
		if absDirect, err := filepath.Abs(cleanRel); err == nil {
			candidates = append(candidates, absDirect)
		}
		for _, base := range bases {
			candidates = append(candidates, filepath.Join(base, cleanRel))
		}
	}

	for _, cand := range candidates {
		absCand, err := filepath.Abs(filepath.Clean(cand))
		if err != nil {
			continue
		}
		allowed := false
		for _, base := range bases {
			if isPathWithinBase(base, absCand) {
				allowed = true
				break
			}
		}
		if !allowed {
			continue
		}
		info, err := os.Stat(absCand)
		if err != nil || info.IsDir() || info.Size() <= 0 || info.Size() > docxMaxLocalImgBytes {
			continue
		}
		// Fail closed if symlinks cannot be resolved or point outside allowed upload dirs.
		realCand, err := filepath.EvalSymlinks(absCand)
		if err != nil {
			continue
		}
		realAllowed := false
		for _, base := range bases {
			realBase, bErr := filepath.EvalSymlinks(base)
			if bErr != nil {
				continue
			}
			if isPathWithinBase(realBase, realCand) {
				realAllowed = true
				break
			}
		}
		if !realAllowed {
			continue
		}
		raw, err := os.ReadFile(realCand)
		if err != nil || len(raw) == 0 || len(raw) > docxMaxLocalImgBytes {
			continue
		}
		return raw, true
	}
	return nil, false
}

// decodeSafeReportImageBytes decodes a data URL, safe local upload path, or raw
// base64 image payload while rejecting SVG payloads, oversized inputs, and path traversal.
func decodeSafeReportImageBytes(src string) ([]byte, bool) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return nil, false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "data:") {
		if strings.Contains(lower, "image/svg") {
			return nil, false
		}
		idx := strings.Index(trimmed, ",")
		if idx <= 0 || idx+1 >= len(trimmed) {
			return nil, false
		}
		payload := strings.TrimSpace(trimmed[idx+1:])
		if len(payload) == 0 || len(payload) > docxMaxBase64InputBytes {
			return nil, false
		}
		if decoded, err := base64.StdEncoding.DecodeString(payload); err == nil && len(decoded) > 0 && len(decoded) <= docxMaxLocalImgBytes {
			return decoded, true
		}
		if decoded, err := base64.RawStdEncoding.DecodeString(payload); err == nil && len(decoded) > 0 && len(decoded) <= docxMaxLocalImgBytes {
			return decoded, true
		}
		return nil, false
	}

	if raw, ok := readSafeLocalImageBytes(trimmed); ok {
		return raw, true
	}

	// Reject anything resembling a file path before attempting base64 fallback.
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\") || strings.Contains(trimmed, "..") {
		return nil, false
	}
	if len(trimmed) > docxMaxBase64InputBytes {
		return nil, false
	}
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) > 0 && len(decoded) <= docxMaxLocalImgBytes {
		return decoded, true
	}
	return nil, false
}

func isValidReportImageConfig(cfg image.Config) bool {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return false
	}
	if cfg.Width > docxMaxImageDimPx || cfg.Height > docxMaxImageDimPx {
		return false
	}
	return int64(cfg.Width)*int64(cfg.Height) <= docxMaxImagePixels
}

func isLikelySVG(raw []byte) bool {
	head := strings.ToLower(strings.TrimSpace(string(raw[:minInt(len(raw), 512)])))
	return strings.Contains(head, "<svg")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// buildFadedWatermarkPNG decodes raw raster image bytes, downscales oversized
// logos (>1000px) preserving aspect ratio, applies 12% alpha opacity in Go, and
// encodes the result as an RGBA/NRGBA PNG suitable for word/media/wm_logo.png.
func buildFadedWatermarkPNG(raw []byte) ([]byte, int, int, error) {
	if len(raw) == 0 || len(raw) > docxMaxLocalImgBytes || isLikelySVG(raw) {
		return nil, 0, 0, fmt.Errorf("empty or unsupported watermark image")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, err
	}
	if !isValidReportImageConfig(cfg) {
		return nil, 0, 0, fmt.Errorf("watermark image dimensions exceed limits")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, err
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("invalid watermark dimensions")
	}

	if w > docxWatermarkMaxPx || h > docxWatermarkMaxPx {
		if w >= h {
			newW := docxWatermarkMaxPx
			newH := (h * docxWatermarkMaxPx) / w
			if newH < 1 {
				newH = 1
			}
			src = downscaleImageBilinear(src, newW, newH)
		} else {
			newH := docxWatermarkMaxPx
			newW := (w * docxWatermarkMaxPx) / h
			if newW < 1 {
				newW = 1
			}
			src = downscaleImageBilinear(src, newW, newH)
		}
		bounds = src.Bounds()
		w, h = bounds.Dx(), bounds.Dy()
	}

	faded := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			c.A = uint8(float64(c.A) * docxWatermarkOpacity)
			faded.SetNRGBA(x, y, c)
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, faded); err != nil {
		return nil, 0, 0, err
	}
	return out.Bytes(), w, h, nil
}

func downscaleImageBilinear(src image.Image, newW, newH int) *image.NRGBA {
	return scaleRegionBilinear(src, src.Bounds(), newW, newH)
}

func scaleRegionBilinear(src image.Image, region image.Rectangle, newW, newH int) *image.NRGBA {
	b := region.Intersect(src.Bounds())
	srcW, srcH := b.Dx(), b.Dy()
	if newW <= 0 || newH <= 0 || srcW <= 0 || srcH <= 0 {
		return &image.NRGBA{}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, newW, newH))

	for y := 0; y < newH; y++ {
		sy := (float64(y)+0.5)*float64(srcH)/float64(newH) - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := y0 + 1
		if y1 >= srcH {
			y1 = srcH - 1
		}
		wy := sy - float64(y0)

		for x := 0; x < newW; x++ {
			sx := (float64(x)+0.5)*float64(srcW)/float64(newW) - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := x0 + 1
			if x1 >= srcW {
				x1 = srcW - 1
			}
			wx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(b.Min.X+x0, b.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(b.Min.X+x1, b.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(b.Min.X+x0, b.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(b.Min.X+x1, b.Min.Y+y1)).(color.NRGBA)

			w00 := (1 - wx) * (1 - wy)
			w10 := wx * (1 - wy)
			w01 := (1 - wx) * wy
			w11 := wx * wy

			// Interpolate in premultiplied space to avoid dark fringes on transparent logos.
			a00 := float64(c00.A) * w00
			a10 := float64(c10.A) * w10
			a01 := float64(c01.A) * w01
			a11 := float64(c11.A) * w11
			alphaSum := a00 + a10 + a01 + a11

			var rOut, gOut, bOut, aOut uint8
			aOut = clampUint8(alphaSum)
			if alphaSum > 0 {
				rOut = clampUint8((float64(c00.R)*a00 + float64(c10.R)*a10 + float64(c01.R)*a01 + float64(c11.R)*a11) / alphaSum)
				gOut = clampUint8((float64(c00.G)*a00 + float64(c10.G)*a10 + float64(c01.G)*a01 + float64(c11.G)*a11) / alphaSum)
				bOut = clampUint8((float64(c00.B)*a00 + float64(c10.B)*a10 + float64(c01.B)*a01 + float64(c11.B)*a11) / alphaSum)
			}
			dst.SetNRGBA(x, y, color.NRGBA{R: rOut, G: gOut, B: bOut, A: aOut})
		}
	}
	return dst
}

// coverCropEvidencePhotoBytes validates image dimensions before decoding,
// crops to the target aspect ratio using center-horizontal / top-biased (25%)
// vertical framing so children's heads/faces are preserved, scales to
// targetW x targetH, and encodes as JPEG (quality 88).
func coverCropEvidencePhotoBytes(raw []byte, targetW, targetH int) ([]byte, bool) {
	if len(raw) == 0 || len(raw) > docxMaxLocalImgBytes || isLikelySVG(raw) || targetW <= 0 || targetH <= 0 {
		return nil, false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !isValidReportImageConfig(cfg) {
		return nil, false
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false
	}
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, false
	}

	targetRatio := float64(targetW) / float64(targetH)
	cropX, cropY, cropW, cropH := 0, 0, srcW, srcH
	if srcW*targetH > targetW*srcH {
		cropH = srcH
		cropW = int(math.Round(float64(srcH) * targetRatio))
		if cropW < 1 {
			cropW = 1
		} else if cropW > srcW {
			cropW = srcW
		}
		cropX = (srcW - cropW) / 2
	} else if srcW*targetH < targetW*srcH {
		cropW = srcW
		cropH = int(math.Round(float64(srcW) / targetRatio))
		if cropH < 1 {
			cropH = 1
		} else if cropH > srcH {
			cropH = srcH
		}
		cropY = (srcH - cropH) / 4
	}

	cropRect := image.Rect(b.Min.X+cropX, b.Min.Y+cropY, b.Min.X+cropX+cropW, b.Min.Y+cropY+cropH)
	scaled := scaleRegionBilinear(src, cropRect, targetW, targetH)
	// Flatten any transparency onto white so JPEG output has no dark artifacts.
	for i := 0; i < len(scaled.Pix); i += 4 {
		a := int(scaled.Pix[i+3])
		if a < 255 {
			inv := 255 - a
			scaled.Pix[i] = uint8((int(scaled.Pix[i])*a + 255*inv) / 255)
			scaled.Pix[i+1] = uint8((int(scaled.Pix[i+1])*a + 255*inv) / 255)
			scaled.Pix[i+2] = uint8((int(scaled.Pix[i+2])*a + 255*inv) / 255)
			scaled.Pix[i+3] = 255
		}
	}

	var out bytes.Buffer
	if err := jpeg.Encode(&out, scaled, &jpeg.Options{Quality: 88}); err != nil {
		return nil, false
	}
	return out.Bytes(), true
}

func clampUint8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

type docxMediaItem struct {
	RelID    string
	FileName string // e.g. "media/img_abc123.jpg"
	Data     []byte
	WidthPx  int
	HeightPx int
}

type docxMediaStore struct {
	items      []docxMediaItem
	byHash     map[string]docxMediaItem
	nextRelNum int
	nextDocPr  int
}

func newDocxMediaStore(startRelNum int) *docxMediaStore {
	return &docxMediaStore{
		byHash:     make(map[string]docxMediaItem),
		nextRelNum: startRelNum,
		nextDocPr:  10,
	}
}

func (m *docxMediaStore) nextDocPrID() int {
	id := m.nextDocPr
	m.nextDocPr++
	return id
}

// addImage normalizes raw raster bytes (transcoding WebP/other decodable formats
// to PNG/JPEG), deduplicates by SHA-256, and registers the media item.
func (m *docxMediaStore) addImage(raw []byte, preferPNG bool) (docxMediaItem, bool) {
	if len(raw) == 0 || len(raw) > docxMaxLocalImgBytes || isLikelySVG(raw) {
		return docxMediaItem{}, false
	}

	rawCfg, _, rawCfgErr := image.DecodeConfig(bytes.NewReader(raw))
	if rawCfgErr != nil || !isValidReportImageConfig(rawCfg) {
		return docxMediaItem{}, false
	}

	ct := http.DetectContentType(raw)
	ext := ""
	data := raw
	switch ct {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/gif":
		ext = ".gif"
	default:
		// Transcode WebP or other Go-decodable images to PNG (for logos) or JPEG (for photos).
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return docxMediaItem{}, false
		}
		var buf bytes.Buffer
		if preferPNG {
			if err := png.Encode(&buf, img); err != nil {
				return docxMediaItem{}, false
			}
			ext = ".png"
		} else {
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
				return docxMediaItem{}, false
			}
			ext = ".jpg"
		}
		data = buf.Bytes()
	}

	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !isValidReportImageConfig(cfg) {
		// Retry full decode+reencode if header matched MIME but payload is malformed/variant.
		img, _, decErr := image.Decode(bytes.NewReader(raw))
		if decErr != nil {
			return docxMediaItem{}, false
		}
		var buf bytes.Buffer
		if preferPNG {
			if err := png.Encode(&buf, img); err != nil {
				return docxMediaItem{}, false
			}
			ext = ".png"
		} else {
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
				return docxMediaItem{}, false
			}
			ext = ".jpg"
		}
		data = buf.Bytes()
		cfg, _, err = image.DecodeConfig(bytes.NewReader(data))
		if err != nil || !isValidReportImageConfig(cfg) {
			return docxMediaItem{}, false
		}
	}

	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	if existing, ok := m.byHash[sum]; ok {
		return existing, true
	}

	relID := fmt.Sprintf("rId%d", m.nextRelNum)
	m.nextRelNum++
	item := docxMediaItem{
		RelID:    relID,
		FileName: fmt.Sprintf("media/img_%s%s", sum[:16], ext),
		Data:     data,
		WidthPx:  cfg.Width,
		HeightPx: cfg.Height,
	}
	m.byHash[sum] = item
	m.items = append(m.items, item)
	return item, true
}

func fitBoxEMU(wPx, hPx int, maxWEMU, maxHEMU int64) (int64, int64) {
	if wPx <= 0 || hPx <= 0 {
		return maxWEMU, maxHEMU
	}
	cx := maxWEMU
	cy := (maxWEMU * int64(hPx)) / int64(wPx)
	if cy > maxHEMU {
		cy = maxHEMU
		cx = (maxHEMU * int64(wPx)) / int64(hPx)
	}
	if cx < 1 {
		cx = 1
	}
	if cy < 1 {
		cy = 1
	}
	return cx, cy
}

// renderStudentReportDOCX builds an A4 Word (.docx) package matching
// renderStudentReportPDF and reportView, including an optional centered
// translucent school-logo watermark in word/header1.xml.
func renderStudentReportDOCX(view *reportView) ([]byte, error) {
	if view == nil {
		return nil, fmt.Errorf("report view is nil")
	}
	v := *view
	normalizeReportView(&v)

	hasWatermark := false
	var wmPNG []byte
	var wmW, wmH int
	if v.ReportWatermarkEnabled && strings.TrimSpace(v.SchoolLogo) != "" {
		if rawLogo, ok := decodeSafeReportImageBytes(v.SchoolLogo); ok {
			if faded, w, h, err := buildFadedWatermarkPNG(rawLogo); err == nil && len(faded) > 0 {
				hasWatermark = true
				wmPNG = faded
				wmW = w
				wmH = h
			}
		}
	}

	// rId1 is styles.xml; rId2 is header1.xml when watermark is active.
	headerRelID := ""
	nextRelNum := 2
	if hasWatermark {
		headerRelID = "rId2"
		nextRelNum = 3
	}
	media := newDocxMediaStore(nextRelNum)

	bodyXML := buildReportDocumentBodyXML(&v, media, headerRelID)

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)

	writeEntry := func(name string, data []byte) error {
		fw, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = fw.Write(data)
		return err
	}

	if err := writeEntry("[Content_Types].xml", []byte(buildDocxContentTypesXML(hasWatermark))); err != nil {
		return nil, err
	}
	if err := writeEntry("_rels/.rels", []byte(buildDocxRootRelsXML())); err != nil {
		return nil, err
	}
	if err := writeEntry("word/styles.xml", []byte(buildDocxStylesXML())); err != nil {
		return nil, err
	}
	if err := writeEntry("word/_rels/document.xml.rels", []byte(buildDocxDocumentRelsXML(headerRelID, media.items))); err != nil {
		return nil, err
	}
	if err := writeEntry("word/document.xml", []byte(bodyXML)); err != nil {
		return nil, err
	}

	if hasWatermark {
		if err := writeEntry("word/header1.xml", []byte(buildDocxWatermarkHeaderXML(wmW, wmH))); err != nil {
			return nil, err
		}
		if err := writeEntry("word/_rels/header1.xml.rels", []byte(buildDocxWatermarkHeaderRelsXML())); err != nil {
			return nil, err
		}
		if err := writeEntry("word/media/wm_logo.png", wmPNG); err != nil {
			return nil, err
		}
	}

	for _, item := range media.items {
		if err := writeEntry("word/"+item.FileName, item.Data); err != nil {
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return zipBuf.Bytes(), nil
}

func buildDocxContentTypesXML(hasWatermark bool) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/contenttypes">`)
	sb.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	sb.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	sb.WriteString(`<Default Extension="png" ContentType="image/png"/>`)
	sb.WriteString(`<Default Extension="jpg" ContentType="image/jpeg"/>`)
	sb.WriteString(`<Default Extension="jpeg" ContentType="image/jpeg"/>`)
	sb.WriteString(`<Default Extension="gif" ContentType="image/gif"/>`)
	sb.WriteString(`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>`)
	sb.WriteString(`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>`)
	if hasWatermark {
		sb.WriteString(`<Override PartName="/word/header1.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"/>`)
	}
	sb.WriteString(`</Types>`)
	return sb.String()
}

func buildDocxRootRelsXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
		`</Relationships>`
}

func buildDocxDocumentRelsXML(headerRelID string, mediaItems []docxMediaItem) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	sb.WriteString(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`)
	if headerRelID != "" {
		sb.WriteString(fmt.Sprintf(
			`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/header" Target="header1.xml"/>`,
			docxXMLEscape(headerRelID),
		))
	}
	for _, item := range mediaItems {
		sb.WriteString(fmt.Sprintf(
			`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="%s"/>`,
			docxXMLEscape(item.RelID),
			docxXMLEscape(item.FileName),
		))
	}
	sb.WriteString(`</Relationships>`)
	return sb.String()
}

func buildDocxWatermarkHeaderRelsXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/wm_logo.png"/>` +
		`</Relationships>`
}

func buildDocxWatermarkHeaderXML(wPx, hPx int) string {
	cx, cy := fitBoxEMU(wPx, hPx, docxWatermarkBoxEMU, docxWatermarkBoxEMU)
	return fmt.Sprintf(
		`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" `+
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" `+
			`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" `+
			`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" `+
			`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
			`<w:p><w:r><w:drawing>`+
			`<wp:anchor distT="0" distB="0" distL="0" distR="0" simplePos="0" relativeHeight="251658240" behindDoc="1" locked="0" layoutInCell="1" allowOverlap="1">`+
			`<wp:simplePos x="0" y="0"/>`+
			`<wp:positionH relativeFrom="page"><wp:align>center</wp:align></wp:positionH>`+
			`<wp:positionV relativeFrom="page"><wp:align>center</wp:align></wp:positionV>`+
			`<wp:extent cx="%d" cy="%d"/>`+
			`<wp:effectExtent l="0" t="0" r="0" b="0"/>`+
			`<wp:wrapNone/>`+
			`<wp:docPr id="1" name="WatermarkLogo"/>`+
			`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
			`<pic:pic>`+
			`<pic:nvPicPr><pic:cNvPr id="1" name="wm_logo.png"/><pic:cNvPicPr/></pic:nvPicPr>`+
			`<pic:blipFill><a:blip r:embed="rId1"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
			`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`+
			`</pic:pic>`+
			`</a:graphicData></a:graphic>`+
			`</wp:anchor>`+
			`</w:drawing></w:r></w:p>`+
			`</w:hdr>`,
		cx, cy, cx, cy,
	)
}

func buildDocxStylesXML() string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:docDefaults>` +
		`<w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>` +
		`<w:color w:val="111827"/>` +
		`<w:sz w:val="24"/><w:szCs w:val="24"/>` +
		`</w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr><w:spacing w:before="0" w:after="60" w:line="260" w:lineRule="auto"/></w:pPr></w:pPrDefault>` +
		`</w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal">` +
		`<w:name w:val="Normal"/>` +
		`</w:style>` +
		`<w:style w:type="table" w:default="1" w:styleId="TableNormal">` +
		`<w:name w:val="Normal Table"/>` +
		`<w:tblPr><w:tblCellMar><w:top w:w="70" w:type="dxa"/><w:left w:w="100" w:type="dxa"/><w:bottom w:w="70" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar></w:tblPr>` +
		`</w:style>` +
		`</w:styles>`
}

func docxInlineDrawingXML(docPrID int, item docxMediaItem, maxWEMU, maxHEMU int64) string {
	cx, cy := fitBoxEMU(item.WidthPx, item.HeightPx, maxWEMU, maxHEMU)
	return fmt.Sprintf(
		`<w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0">`+
			`<wp:extent cx="%d" cy="%d"/>`+
			`<wp:effectExtent l="0" t="0" r="0" b="0"/>`+
			`<wp:docPr id="%d" name="Img%d"/>`+
			`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
			`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
			`<pic:pic>`+
			`<pic:nvPicPr><pic:cNvPr id="%d" name="%s"/><pic:cNvPicPr/></pic:nvPicPr>`+
			`<pic:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
			`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>`+
			`</pic:pic>`+
			`</a:graphicData></a:graphic>`+
			`</wp:inline></w:drawing>`,
		cx, cy, docPrID, docPrID, docPrID, docxXMLEscape(item.FileName), docxXMLEscape(item.RelID), cx, cy,
	)
}

func docxTableBordersXML(color string, sz int) string {
	if color == "" {
		return `<w:tblBorders>` +
			`<w:top w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
			`<w:left w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
			`<w:bottom w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
			`<w:right w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
			`<w:insideH w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
			`<w:insideV w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
			`</w:tblBorders>`
	}
	return fmt.Sprintf(
		`<w:tblBorders>`+
			`<w:top w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`+
			`<w:left w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`+
			`<w:bottom w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`+
			`<w:right w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`+
			`<w:insideH w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`+
			`<w:insideV w:val="single" w:sz="%d" w:space="0" w:color="%s"/>`+
			`</w:tblBorders>`,
		sz, color, sz, color, sz, color, sz, color, sz, color, sz, color,
	)
}

func docxTblGridXML(widths ...int) string {
	var sb strings.Builder
	sb.WriteString(`<w:tblGrid>`)
	for _, w := range widths {
		sb.WriteString(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, w))
	}
	sb.WriteString(`</w:tblGrid>`)
	return sb.String()
}

type docxRunStyle struct {
	Bold      bool
	Italic    bool
	Underline bool
	SizeHalf  int    // half-points, e.g. 24 = 12pt; 0 uses default (24)
	Color     string // hex without #
}

func docxRunXML(text string, st docxRunStyle) string {
	var rpr strings.Builder
	rpr.WriteString(`<w:rPr>`)
	rpr.WriteString(`<w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>`)
	if st.Bold {
		rpr.WriteString(`<w:b/>`)
	}
	if st.Italic {
		rpr.WriteString(`<w:i/>`)
	}
	if st.Underline {
		rpr.WriteString(`<w:u w:val="single"/>`)
	}
	if st.Color != "" {
		rpr.WriteString(fmt.Sprintf(`<w:color w:val="%s"/>`, st.Color))
	}
	if st.SizeHalf > 0 {
		rpr.WriteString(fmt.Sprintf(`<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, st.SizeHalf, st.SizeHalf))
	}
	rpr.WriteString(`</w:rPr>`)
	return fmt.Sprintf(`<w:r>%s<w:t xml:space="preserve">%s</w:t></w:r>`, rpr.String(), docxXMLEscape(text))
}

func docxParaXML(align string, before, after int, keepNext bool, runsXML string) string {
	var ppr strings.Builder
	ppr.WriteString(`<w:pPr>`)
	if keepNext {
		ppr.WriteString(`<w:keepNext/>`)
	}
	if align != "" {
		ppr.WriteString(fmt.Sprintf(`<w:jc w:val="%s"/>`, align))
	}
	if before >= 0 || after >= 0 {
		bVal := 0
		if before > 0 {
			bVal = before
		}
		aVal := 40
		if after >= 0 {
			aVal = after
		}
		ppr.WriteString(fmt.Sprintf(`<w:spacing w:before="%d" w:after="%d" w:line="250" w:lineRule="auto"/>`, bVal, aVal))
	}
	ppr.WriteString(`</w:pPr>`)
	return `<w:p>` + ppr.String() + runsXML + `</w:p>`
}

type docxCellOpts struct {
	Width     int
	GridSpan  int
	VMerge    string // "restart" or "continue"
	ShadeFill string // hex without #
	VAlign    string // "center" or "top"
	NoBorders bool
	PadTB     int // optional top/bottom cell margin in dxa
}

func docxCellXML(opts docxCellOpts, contentXML string) string {
	var tcPr strings.Builder
	tcPr.WriteString(`<w:tcPr>`)
	tcPr.WriteString(fmt.Sprintf(`<w:tcW w:w="%d" w:type="dxa"/>`, opts.Width))
	if opts.GridSpan > 1 {
		tcPr.WriteString(fmt.Sprintf(`<w:gridSpan w:val="%d"/>`, opts.GridSpan))
	}
	if opts.VMerge == "restart" {
		tcPr.WriteString(`<w:vMerge w:val="restart"/>`)
	} else if opts.VMerge == "continue" {
		tcPr.WriteString(`<w:vMerge/>`)
	}
	if opts.NoBorders {
		tcPr.WriteString(`<w:tcBorders><w:top w:val="none"/><w:left w:val="none"/><w:bottom w:val="none"/><w:right w:val="none"/></w:tcBorders>`)
	}
	if opts.ShadeFill != "" {
		tcPr.WriteString(fmt.Sprintf(`<w:shd w:val="clear" w:color="auto" w:fill="%s"/>`, opts.ShadeFill))
	}
	if opts.PadTB > 0 {
		tcPr.WriteString(fmt.Sprintf(`<w:tcMar><w:top w:w="%d" w:type="dxa"/><w:bottom w:w="%d" w:type="dxa"/></w:tcMar>`, opts.PadTB, opts.PadTB))
	}
	if opts.VAlign != "" {
		tcPr.WriteString(fmt.Sprintf(`<w:vAlign w:val="%s"/>`, opts.VAlign))
	}
	tcPr.WriteString(`</w:tcPr>`)
	if contentXML == "" {
		contentXML = `<w:p/>`
	}
	return `<w:tc>` + tcPr.String() + contentXML + `</w:tc>`
}

func buildReportDocumentBodyXML(v *reportView, media *docxMediaStore, headerRelID string) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	sb.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">`)
	sb.WriteString(`<w:body>`)

	// 1. Kop Header (borderless 2-col table + emerald bottom accent border)
	appendDocxKopHeader(&sb, v, media)

	// 2. Biodata Grid
	appendDocxBiodata(&sb, v)

	romanNumerals := []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"}
	sectionIdx := 0

	// 3. Section I: Nilai Perelemen (All elements in ONE continuous connected table)
	if len(v.Narratives) > 0 {
		sb.WriteString(docxSectionTitleXML(romanNumerals[sectionIdx] + ". NILAI PERELEMEN"))
		sectionIdx++
		appendDocxNarrativesTable(&sb, v.Narratives, media)
	}

	// 4. Section II+: Matrix or Numeric Groups
	for _, grp := range v.Groups {
		numeral := fmt.Sprintf("%d.", sectionIdx+1)
		if sectionIdx < len(romanNumerals) {
			numeral = romanNumerals[sectionIdx] + "."
		}
		sectionIdx++

		sb.WriteString(docxSectionTitleXML(strings.TrimSpace(numeral + " " + strings.ToUpper(grp.GroupName))))

		if grp.IsMatrix {
			appendDocxMatrixGroup(&sb, grp)
		} else if len(grp.Rows) > 0 {
			appendDocxNumericGroup(&sb, grp)
		}
	}

	if !v.IsTKFormat {
		summary := fmt.Sprintf("Rata-rata: %.2f | Ranking: %d", v.Average, v.Rank)
		sb.WriteString(docxParaXML("right", 60, 120, false, docxRunXML(summary, docxRunStyle{Bold: true, SizeHalf: 24})))
	}

	// 5. KESEHATAN FISIK (13 rows)
	if len(v.HealthRows) > 0 {
		appendDocxHealthTable(&sb, v.HealthRows)
	}

	// 6. Attendance, Catatan Wali Kelas, Refleksi Orang Tua
	appendDocxAttendanceAndNotes(&sb, v)

	// 7. 2-Row Borderless Signature Table
	appendDocxSignatures(&sb, v)

	// Section properties (A4 portrait, 10mm margins, optional watermark headerReference)
	sb.WriteString(`<w:sectPr>`)
	if headerRelID != "" {
		sb.WriteString(fmt.Sprintf(`<w:headerReference w:type="default" r:id="%s"/>`, docxXMLEscape(headerRelID)))
	}
	sb.WriteString(fmt.Sprintf(`<w:pgSz w:w="%d" w:h="%d"/>`, docxPageWidthDxa, docxPageHeightDxa))
	sb.WriteString(fmt.Sprintf(`<w:pgMar w:top="%d" w:right="%d" w:bottom="%d" w:left="%d" w:header="450" w:footer="450" w:gutter="0"/>`,
		docxMarginDxa, docxMarginDxa, docxMarginDxa, docxMarginDxa))
	sb.WriteString(`</w:sectPr>`)
	sb.WriteString(`</w:body></w:document>`)
	return sb.String()
}

func docxSectionTitleXML(title string) string {
	return docxParaXML("left", 160, 60, true, docxRunXML(strings.ToUpper(strings.TrimSpace(title)), docxRunStyle{
		Bold:     true,
		SizeHalf: 24,
		Color:    "065F46",
	}))
}

func appendDocxKopHeader(sb *strings.Builder, v *reportView, media *docxMediaStore) {
	var logoItem docxMediaItem
	hasLogo := false
	if rawLogo, ok := decodeSafeReportImageBytes(v.SchoolLogo); ok {
		if item, added := media.addImage(rawLogo, true); added {
			logoItem = item
			hasLogo = true
		}
	}

	title := strings.TrimSpace(v.ReportTitle)
	if title == "" {
		title = "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK"
	}
	addrLine := strings.TrimSpace(v.SchoolAddress)
	if npsn := strings.TrimSpace(v.SchoolNPSN); npsn != "" {
		if addrLine != "" {
			addrLine += " | NPSN: " + npsn
		} else {
			addrLine = "NPSN: " + npsn
		}
	}

	const leftW = 1350
	const rightW = docxContentWidthDxa - leftW

	leftContent := docxParaXML("center", 0, 0, false, "")
	if hasLogo {
		// 18mm = 648000 EMU
		drawing := docxInlineDrawingXML(media.nextDocPrID(), logoItem, 648000, 648000)
		leftContent = docxParaXML("center", 0, 0, false, `<w:r>`+drawing+`</w:r>`)
	}

	var rightContent strings.Builder
	rightContent.WriteString(docxParaXML("center", 0, 20, false, docxRunXML(strings.ToUpper(title), docxRunStyle{
		Bold:     true,
		SizeHalf: 26,
		Color:    "334155",
	})))
	rightContent.WriteString(docxParaXML("center", 0, 20, false, docxRunXML(strings.ToUpper(strings.TrimSpace(v.SchoolName)), docxRunStyle{
		Bold:     true,
		SizeHalf: 28,
		Color:    "065F46",
	})))
	if addrLine != "" {
		rightContent.WriteString(docxParaXML("center", 0, 0, false, docxRunXML(addrLine, docxRunStyle{
			SizeHalf: 20,
			Color:    "64748B",
		})))
	}

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(`<w:tblBorders>` +
		`<w:top w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:left w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:bottom w:val="double" w:sz="12" w:space="0" w:color="059669"/>` +
		`<w:right w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:insideH w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:insideV w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`</w:tblBorders>`)
	sb.WriteString(`<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="60" w:type="dxa"/><w:bottom w:w="100" w:type="dxa"/><w:right w:w="60" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(leftW, rightW))
	sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
	sb.WriteString(docxCellXML(docxCellOpts{Width: leftW, VAlign: "center", NoBorders: true}, leftContent))
	sb.WriteString(docxCellXML(docxCellOpts{Width: rightW, VAlign: "center", NoBorders: true}, rightContent.String()))
	sb.WriteString(`</w:tr></w:tbl>`)
	sb.WriteString(docxParaXML("left", 0, 80, false, ""))
}

func appendDocxBiodata(sb *strings.Builder, v *reportView) {
	semesterStr := fmt.Sprintf("%d", v.Semester)
	if v.Semester == 1 {
		semesterStr = "1 (Satu)"
	} else if v.Semester == 2 {
		semesterStr = "2 (Dua)"
	}

	cols := []int{1600, 220, 3650, 1850, 220, 3230} // sum = 10770
	bioCell := func(w int, text string, bold bool) string {
		return docxCellXML(docxCellOpts{Width: w, ShadeFill: "F8FAFC", VAlign: "top", NoBorders: true},
			docxParaXML("left", 10, 20, false, docxRunXML(text, docxRunStyle{Bold: bold, SizeHalf: 24, Color: "1E293B"})))
	}
	bioRow := func(l1, v1 string, b1 bool, l2, v2 string, b2 bool) string {
		c2 := ":"
		if l2 == "" {
			c2 = ""
		}
		return `<w:tr><w:trPr><w:cantSplit/></w:trPr>` +
			bioCell(cols[0], l1, false) +
			bioCell(cols[1], ":", false) +
			bioCell(cols[2], v1, b1) +
			bioCell(cols[3], l2, false) +
			bioCell(cols[4], c2, false) +
			bioCell(cols[5], v2, b2) +
			`</w:tr>`
	}

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(`<w:tblBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:left w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:right w:val="single" w:sz="4" w:space="0" w:color="CBD5E1"/>` +
		`<w:insideH w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`<w:insideV w:val="none" w:sz="0" w:space="0" w:color="auto"/>` +
		`</w:tblBorders>`)
	sb.WriteString(`<w:tblCellMar><w:top w:w="50" w:type="dxa"/><w:left w:w="90" w:type="dxa"/><w:bottom w:w="50" w:type="dxa"/><w:right w:w="90" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(cols...))
	sb.WriteString(bioRow("Nama Siswa", v.StudentName, true, "Semester", semesterStr, false))
	sb.WriteString(bioRow("Kelas", v.ClassName, true, "Tahun Ajaran", v.AcademicYear, true))
	sb.WriteString(bioRow("Fase", "Pondasi", false, "", "", false))
	sb.WriteString(`</w:tbl>`)
}

func appendDocxNarrativesTable(sb *strings.Builder, narratives []reportNarrativeView, media *docxMediaStore) {
	if len(narratives) == 0 {
		return
	}

	// All Section I elements share ONE continuous 3-column table so rows
	// connect seamlessly without vertical gaps between elements.
	colW := docxContentWidthDxa / 3 // 3590 each
	wTotal := colW * 3              // 10770

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, wTotal))
	sb.WriteString(docxTableBordersXML("A7F3D0", 6))
	sb.WriteString(`<w:tblCellMar><w:top w:w="60" w:type="dxa"/><w:left w:w="100" w:type="dxa"/><w:bottom w:w="60" w:type="dxa"/><w:right w:w="100" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(colW, colW, colW))

	for _, nar := range narratives {
		elemTitle := strings.ToUpper(strings.TrimSpace(nar.ElementName))
		if elemTitle == "" {
			elemTitle = "ELEMEN PERKEMBANGAN"
		}

		// Build justified 12pt narrative paragraphs split on '\n' with firstLine indent.
		var narContent strings.Builder
		rawParas := strings.Split(strings.TrimSpace(nar.Text), "\n")
		addedPara := false
		for _, p := range rawParas {
			trimmed := strings.TrimSpace(p)
			if trimmed == "" {
				continue
			}
			addedPara = true
			narContent.WriteString(fmt.Sprintf(
				`<w:p><w:pPr><w:jc w:val="both"/><w:ind w:firstLine="420"/><w:spacing w:before="0" w:after="80" w:line="260" w:lineRule="auto"/></w:pPr>%s</w:p>`,
				docxRunXML(trimmed, docxRunStyle{SizeHalf: 24, Color: "1E293B"}),
			))
		}
		if !addedPara {
			narContent.WriteString(`<w:p><w:pPr><w:jc w:val="left"/><w:spacing w:before="0" w:after="80" w:line="260" w:lineRule="auto"/></w:pPr>` +
				docxRunXML("-", docxRunStyle{SizeHalf: 24}) + `</w:p>`)
		}

		// Row 1: Element banner (compact 45 dxa top/bottom padding, 12pt bold)
		sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: wTotal, GridSpan: 3, ShadeFill: "ECFDF5", VAlign: "center", PadTB: 45},
			docxParaXML("center", 0, 0, true, docxRunXML(elemTitle, docxRunStyle{Bold: true, SizeHalf: 24, Color: "065F46"}))))
		sb.WriteString(`</w:tr>`)

		// Row 2: Narrative paragraphs (splittable across pages, 60 dxa top/bottom padding)
		sb.WriteString(`<w:tr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: wTotal, GridSpan: 3, VAlign: "top", PadTB: 60}, narContent.String()))
		sb.WriteString(`</w:tr>`)

		// Row 3: Lampiran sub-header (compact 45 dxa top/bottom padding, 11pt bold)
		sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: wTotal, GridSpan: 3, ShadeFill: "F0FDF4", VAlign: "center", PadTB: 45},
			docxParaXML("center", 0, 0, true, docxRunXML("LAMPIRAN "+elemTitle, docxRunStyle{Bold: true, SizeHalf: 22, Color: "047857"}))))
		sb.WriteString(`</w:tr>`)

		// Row 4: 3 Photo Slots (~54mm = 3062 dxa row height, uniform 5:4 crop)
		slots := nar.PhotoSlots
		if len(slots) < 3 {
			slots = buildPhotoSlots(nar.Evidences)
		}
		sb.WriteString(`<w:tr><w:trPr><w:cantSplit/><w:trHeight w:val="3062" w:hRule="atLeast"/></w:trPr>`)
		for i := 0; i < 3; i++ {
			var ev reportEvidenceView
			if i < len(slots) {
				ev = slots[i]
			}
			var slotContent strings.Builder
			var rawImg []byte
			if strings.TrimSpace(ev.Path) != "" {
				if b, ok := readSafeLocalImageBytes(ev.Path); ok {
					rawImg = b
				}
			}
			if len(rawImg) == 0 && strings.TrimSpace(string(ev.DataURL)) != "" {
				if b, ok := decodeSafeReportImageBytes(string(ev.DataURL)); ok {
					rawImg = b
				}
			}
			placed := false
			if len(rawImg) > 0 {
				if cropped, ok := coverCropEvidencePhotoBytes(rawImg, 650, 520); ok {
					if item, ok := media.addImage(cropped, false); ok {
						// Uniform 5:4 box: 54mm x 43.2mm (1944000 x 1555200 EMU)
						drawing := docxInlineDrawingXML(media.nextDocPrID(), item, 1944000, 1555200)
						slotContent.WriteString(docxParaXML("center", 10, 20, false, `<w:r>`+drawing+`</w:r>`))
						placed = true
					}
				}
			}
			caption := strings.TrimSpace(ev.Caption)
			if placed && caption != "" {
				slotContent.WriteString(docxParaXML("center", 10, 0, false, docxRunXML(caption, docxRunStyle{SizeHalf: 18, Color: "475569"})))
			} else if !placed {
				// Keep clean blank bordered cell when empty or image skipped.
				slotContent.WriteString(docxParaXML("center", 0, 0, false, ""))
			}
			sb.WriteString(docxCellXML(docxCellOpts{Width: colW, ShadeFill: "FAFDFB", VAlign: "center"}, slotContent.String()))
		}
		sb.WriteString(`</w:tr>`)
	}

	sb.WriteString(`</w:tbl>`)
	sb.WriteString(docxParaXML("left", 0, 80, false, ""))
}

func appendDocxMatrixGroup(sb *strings.Builder, grp ReportGroupData) {
	subTables := grp.MatrixTables
	if len(subTables) == 0 {
		opts := grp.Options
		if len(opts) == 0 {
			opts = defaultMatrixOptions(grp.Rows)
		}
		subTables = partitionMatrixSubTables(grp.Rows, opts)
	}

	for _, tbl := range subTables {
		opts := tbl.Options
		if len(opts) == 0 {
			opts = defaultMatrixOptions(tbl.Rows)
		}
		noW := 600
		nilaiTotalW := 3800
		if len(opts) > 3 {
			nilaiTotalW = 4200
		}
		optW := nilaiTotalW / len(opts)
		capaianW := docxContentWidthDxa - noW - optW*len(opts)

		colWidths := make([]int, 0, 2+len(opts))
		colWidths = append(colWidths, noW, capaianW)
		for range opts {
			colWidths = append(colWidths, optW)
		}

		sb.WriteString(`<w:tbl><w:tblPr>`)
		sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
		sb.WriteString(docxTableBordersXML("CBD5E1", 6))
		sb.WriteString(`<w:tblCellMar><w:top w:w="60" w:type="dxa"/><w:left w:w="90" w:type="dxa"/><w:bottom w:w="60" w:type="dxa"/><w:right w:w="90" w:type="dxa"/></w:tblCellMar>`)
		sb.WriteString(`</w:tblPr>`)
		sb.WriteString(docxTblGridXML(colWidths...))

		// 2-row merged matrix header
		sb.WriteString(`<w:tr><w:trPr><w:tblHeader/><w:cantSplit/></w:trPr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: noW, VMerge: "restart", ShadeFill: "ECFDF5", VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML("No", docxRunStyle{Bold: true, SizeHalf: 20, Color: "065F46"}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: capaianW, VMerge: "restart", ShadeFill: "ECFDF5", VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML("CAPAIAN "+strings.ToUpper(grp.GroupName), docxRunStyle{Bold: true, SizeHalf: 20, Color: "065F46"}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: optW * len(opts), GridSpan: len(opts), ShadeFill: "ECFDF5", VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML("NILAI", docxRunStyle{Bold: true, SizeHalf: 20, Color: "065F46"}))))
		sb.WriteString(`</w:tr>`)

		sb.WriteString(`<w:tr><w:trPr><w:tblHeader/><w:cantSplit/></w:trPr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: noW, VMerge: "continue", ShadeFill: "ECFDF5"}, ""))
		sb.WriteString(docxCellXML(docxCellOpts{Width: capaianW, VMerge: "continue", ShadeFill: "ECFDF5"}, ""))
		for _, opt := range opts {
			sb.WriteString(docxCellXML(docxCellOpts{Width: optW, ShadeFill: "ECFDF5", VAlign: "center"},
				docxParaXML("center", 0, 0, false, docxRunXML(strings.ToUpper(strings.TrimSpace(opt)), docxRunStyle{Bold: true, SizeHalf: 17, Color: "065F46"}))))
		}
		sb.WriteString(`</w:tr>`)

		blocks := tbl.ParentBlocks
		if len(blocks) == 0 {
			blocks = buildParentBlocks(tbl.Rows)
		}

		for _, block := range blocks {
			if block.HasTitle {
				sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
				noVMerge := ""
				if len(block.Children) > 0 {
					noVMerge = "restart"
				}
				sb.WriteString(docxCellXML(docxCellOpts{Width: noW, VMerge: noVMerge, ShadeFill: "F1F5F9", VAlign: "center"},
					docxParaXML("center", 0, 0, false, docxRunXML(fmt.Sprintf("%d", block.No), docxRunStyle{Bold: true, SizeHalf: 20}))))
				sb.WriteString(docxCellXML(docxCellOpts{Width: capaianW, ShadeFill: "F1F5F9", VAlign: "center"},
					docxParaXML("left", 0, 0, false, docxRunXML(block.Title, docxRunStyle{Bold: true, SizeHalf: 20, Color: "0F172A"}))))
				for range opts {
					sb.WriteString(docxCellXML(docxCellOpts{Width: optW, ShadeFill: "F1F5F9"}, ""))
				}
				sb.WriteString(`</w:tr>`)

				for _, child := range block.Children {
					sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
					sb.WriteString(docxCellXML(docxCellOpts{Width: noW, VMerge: "continue"}, ""))
					sb.WriteString(docxCellXML(docxCellOpts{Width: capaianW, VAlign: "center"},
						docxParaXML("left", 0, 0, false, docxRunXML(child.Subject, docxRunStyle{SizeHalf: 20}))))
					val := strings.TrimSpace(child.FinalScoreStr)
					for _, opt := range opts {
						mark := ""
						if strings.EqualFold(val, strings.TrimSpace(opt)) {
							mark = "✓"
						}
						sb.WriteString(docxCellXML(docxCellOpts{Width: optW, VAlign: "center"},
							docxParaXML("center", 0, 0, false, docxRunXML(mark, docxRunStyle{Bold: true, SizeHalf: 22, Color: "059669"}))))
					}
					sb.WriteString(`</w:tr>`)
				}
			} else {
				for cIdx, child := range block.Children {
					sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
					vMerge := ""
					noLabel := ""
					if len(block.Children) > 1 {
						if cIdx == 0 {
							vMerge = "restart"
							noLabel = fmt.Sprintf("%d", block.No)
						} else {
							vMerge = "continue"
						}
					} else {
						noLabel = fmt.Sprintf("%d", block.No)
					}
					sb.WriteString(docxCellXML(docxCellOpts{Width: noW, VMerge: vMerge, VAlign: "center"},
						docxParaXML("center", 0, 0, false, docxRunXML(noLabel, docxRunStyle{SizeHalf: 20}))))
					sb.WriteString(docxCellXML(docxCellOpts{Width: capaianW, VAlign: "center"},
						docxParaXML("left", 0, 0, false, docxRunXML(child.Subject, docxRunStyle{SizeHalf: 20}))))
					val := strings.TrimSpace(child.FinalScoreStr)
					for _, opt := range opts {
						mark := ""
						if strings.EqualFold(val, strings.TrimSpace(opt)) {
							mark = "✓"
						}
						sb.WriteString(docxCellXML(docxCellOpts{Width: optW, VAlign: "center"},
							docxParaXML("center", 0, 0, false, docxRunXML(mark, docxRunStyle{Bold: true, SizeHalf: 22, Color: "059669"}))))
					}
					sb.WriteString(`</w:tr>`)
				}
			}
		}

		sb.WriteString(`</w:tbl>`)
		sb.WriteString(docxParaXML("left", 0, 80, false, ""))
	}
}

func appendDocxNumericGroup(sb *strings.Builder, grp ReportGroupData) {
	widths := []int{600, 4170, 1350, 1150, 3500} // sum = 10770
	headers := []string{"No", "Mata Pelajaran / Indikator", "Nilai Akhir", "Predikat", "Catatan"}

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(docxTableBordersXML("CBD5E1", 6))
	sb.WriteString(`<w:tblCellMar><w:top w:w="60" w:type="dxa"/><w:left w:w="90" w:type="dxa"/><w:bottom w:w="60" w:type="dxa"/><w:right w:w="90" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(widths...))

	sb.WriteString(`<w:tr><w:trPr><w:tblHeader/><w:cantSplit/></w:trPr>`)
	for i, h := range headers {
		align := "center"
		if i == 2 {
			align = "right"
		}
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[i], ShadeFill: "ECFDF5", VAlign: "center"},
			docxParaXML(align, 0, 0, false, docxRunXML(h, docxRunStyle{Bold: true, SizeHalf: 20, Color: "065F46"}))))
	}
	sb.WriteString(`</w:tr>`)

	for idx, row := range grp.Rows {
		sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[0], VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML(fmt.Sprintf("%d", idx+1), docxRunStyle{SizeHalf: 20}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[1], VAlign: "center"},
			docxParaXML("left", 0, 0, false, docxRunXML(row.Subject, docxRunStyle{SizeHalf: 20}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[2], VAlign: "center"},
			docxParaXML("right", 0, 0, false, docxRunXML(fmt.Sprintf("%.2f", row.FinalScore), docxRunStyle{SizeHalf: 20}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[3], VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML(row.Predicate, docxRunStyle{SizeHalf: 20}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[4], VAlign: "center"},
			docxParaXML("left", 0, 0, false, docxRunXML(row.Notes, docxRunStyle{SizeHalf: 20}))))
		sb.WriteString(`</w:tr>`)
	}
	sb.WriteString(`</w:tbl>`)
	sb.WriteString(docxParaXML("left", 0, 80, false, ""))
}

func appendDocxHealthTable(sb *strings.Builder, rows []reportHealthRow) {
	sb.WriteString(docxSectionTitleXML("KESEHATAN FISIK"))

	widths := []int{600, 5370, 1600, 1600, 1600} // sum = 10770
	headers := []string{"NO", "PEMERIKSAAN KESEHATAN", "KURANG", "CUKUP", "BAIK"}

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(docxTableBordersXML("CBD5E1", 6))
	sb.WriteString(`<w:tblCellMar><w:top w:w="55" w:type="dxa"/><w:left w:w="90" w:type="dxa"/><w:bottom w:w="55" w:type="dxa"/><w:right w:w="90" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(widths...))

	sb.WriteString(`<w:tr><w:trPr><w:tblHeader/><w:cantSplit/></w:trPr>`)
	for i, h := range headers {
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[i], ShadeFill: "ECFDF5", VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML(h, docxRunStyle{Bold: true, SizeHalf: 20, Color: "065F46"}))))
	}
	sb.WriteString(`</w:tr>`)

	for _, row := range rows {
		sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[0], VAlign: "center"},
			docxParaXML("center", 0, 0, false, docxRunXML(fmt.Sprintf("%d", row.No), docxRunStyle{SizeHalf: 20}))))
		sb.WriteString(docxCellXML(docxCellOpts{Width: widths[1], VAlign: "center"},
			docxParaXML("left", 0, 0, false, docxRunXML(row.Label, docxRunStyle{SizeHalf: 20}))))
		if row.IsMetric {
			sb.WriteString(docxCellXML(docxCellOpts{Width: widths[2] + widths[3] + widths[4], GridSpan: 3, VAlign: "center"},
				docxParaXML("center", 0, 0, false, docxRunXML(row.ValueStr, docxRunStyle{Bold: true, SizeHalf: 20}))))
		} else {
			for rating := 1; rating <= 3; rating++ {
				mark := ""
				if row.Rating == rating {
					mark = "✓"
				}
				sb.WriteString(docxCellXML(docxCellOpts{Width: widths[2], VAlign: "center"},
					docxParaXML("center", 0, 0, false, docxRunXML(mark, docxRunStyle{Bold: true, SizeHalf: 22, Color: "059669"}))))
			}
		}
		sb.WriteString(`</w:tr>`)
	}
	sb.WriteString(`</w:tbl>`)
	sb.WriteString(docxParaXML("left", 0, 80, false, ""))
}

func appendDocxAttendanceAndNotes(sb *strings.Builder, v *reportView) {
	attRuns := docxRunXML("Kehadiran:   ", docxRunStyle{Bold: true, SizeHalf: 24, Color: "334155"}) +
		docxRunXML(fmt.Sprintf("Sakit: %d hari   |   Izin: %d hari   |   Alpha: %d hari", v.SickDays, v.PermissionDays, v.AbsentDays),
			docxRunStyle{SizeHalf: 24, Color: "1E293B"})
	sb.WriteString(docxParaXML("left", 80, 80, false, attRuns))

	// Catatan Wali Kelas
	noteText := strings.TrimSpace(v.HomeroomNote)
	var noteBody strings.Builder
	noteBody.WriteString(docxParaXML("left", 0, 30, false, docxRunXML("CATATAN WALI KELAS", docxRunStyle{Bold: true, SizeHalf: 22, Color: "6B21A8"})))
	if noteText == "" {
		noteBody.WriteString(docxParaXML("left", 0, 0, false, docxRunXML("-", docxRunStyle{Italic: true, SizeHalf: 24, Color: "3B0764"})))
	} else {
		for _, line := range strings.Split(strings.ReplaceAll(noteText, "\r\n", "\n"), "\n") {
			noteBody.WriteString(docxParaXML("left", 0, 20, false, docxRunXML(line, docxRunStyle{Italic: true, SizeHalf: 24, Color: "3B0764"})))
		}
	}
	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(docxTableBordersXML("E9D5FF", 6))
	sb.WriteString(`<w:tblCellMar><w:top w:w="90" w:type="dxa"/><w:left w:w="130" w:type="dxa"/><w:bottom w:w="90" w:type="dxa"/><w:right w:w="130" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(docxContentWidthDxa))
	sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
	sb.WriteString(docxCellXML(docxCellOpts{Width: docxContentWidthDxa, ShadeFill: "FAF5FF", VAlign: "top"}, noteBody.String()))
	sb.WriteString(`</w:tr></w:tbl>`)
	sb.WriteString(docxParaXML("left", 0, 60, false, ""))

	// Refleksi Orang Tua (always bordered; tall blank writing box when empty)
	reflectionText := strings.TrimSpace(v.ParentReflectionText)
	trPr := `<w:trPr><w:cantSplit/>`
	if reflectionText == "" {
		trPr += `<w:trHeight w:val="1800" w:hRule="atLeast"/>`
	}
	trPr += `</w:trPr>`

	var reflBody strings.Builder
	reflBody.WriteString(docxParaXML("left", 0, 30, false, docxRunXML("REFLEKSI ORANG TUA", docxRunStyle{Bold: true, SizeHalf: 22, Color: "047857"})))
	if reflectionText != "" {
		for _, line := range strings.Split(strings.ReplaceAll(reflectionText, "\r\n", "\n"), "\n") {
			reflBody.WriteString(docxParaXML("left", 0, 20, false, docxRunXML(line, docxRunStyle{SizeHalf: 24, Color: "064E3B"})))
		}
	} else {
		reflBody.WriteString(docxParaXML("left", 0, 0, false, ""))
	}

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(docxTableBordersXML("BBF7D0", 6))
	sb.WriteString(`<w:tblCellMar><w:top w:w="90" w:type="dxa"/><w:left w:w="130" w:type="dxa"/><w:bottom w:w="90" w:type="dxa"/><w:right w:w="130" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(docxContentWidthDxa))
	sb.WriteString(`<w:tr>` + trPr)
	sb.WriteString(docxCellXML(docxCellOpts{Width: docxContentWidthDxa, ShadeFill: "F0FDF4", VAlign: "top"}, reflBody.String()))
	sb.WriteString(`</w:tr></w:tbl>`)
}

func appendDocxSignatures(sb *strings.Builder, v *reportView) {
	sb.WriteString(docxParaXML("left", 160, 40, true, ""))

	halfW := docxContentWidthDxa / 2 // 5385 each
	place := strings.TrimSpace(v.ReportPlace)
	date := strings.TrimSpace(v.ReportDate)
	placeDate := date
	if place != "" && date != "" {
		placeDate = place + ", " + date
	} else if place != "" {
		placeDate = place
	}

	principalTitle := "Kepala Sekolah"
	if schoolName := strings.TrimSpace(v.SchoolName); schoolName != "" {
		principalTitle = "Kepala " + schoolName
	}

	var leftCell strings.Builder
	leftCell.WriteString(docxParaXML("center", 0, 0, true, docxRunXML("Mengetahui :", docxRunStyle{SizeHalf: 24})))
	leftCell.WriteString(docxParaXML("center", 0, 0, true, docxRunXML("Orang Tua/Wali", docxRunStyle{SizeHalf: 24})))
	leftCell.WriteString(docxParaXML("center", 720, 0, true, docxRunXML(v.ParentName, docxRunStyle{Bold: true, Underline: true, SizeHalf: 24})))

	var rightCell strings.Builder
	rightCell.WriteString(docxParaXML("center", 0, 0, true, docxRunXML(placeDate, docxRunStyle{SizeHalf: 24})))
	rightCell.WriteString(docxParaXML("center", 0, 0, true, docxRunXML("Wali Kelas", docxRunStyle{SizeHalf: 24})))
	rightCell.WriteString(docxParaXML("center", 720, 0, true, docxRunXML(v.HomeroomTeach, docxRunStyle{Bold: true, Underline: true, SizeHalf: 24})))
	if nip := strings.TrimSpace(v.HomeroomTeachNIP); nip != "" {
		rightCell.WriteString(docxParaXML("center", 20, 0, true, docxRunXML("NIP. "+nip, docxRunStyle{SizeHalf: 18, Color: "334155"})))
	}

	var row2Cell strings.Builder
	row2Cell.WriteString(docxParaXML("center", 160, 0, true, docxRunXML("Mengetahui :", docxRunStyle{SizeHalf: 24})))
	row2Cell.WriteString(docxParaXML("center", 0, 0, true, docxRunXML(principalTitle, docxRunStyle{SizeHalf: 24})))
	row2Cell.WriteString(docxParaXML("center", 720, 0, false, docxRunXML(v.PrincipalName, docxRunStyle{Bold: true, Underline: true, SizeHalf: 24})))
	if nip := strings.TrimSpace(v.PrincipalNIP); nip != "" {
		row2Cell.WriteString(docxParaXML("center", 20, 0, false, docxRunXML("NIP. "+nip, docxRunStyle{SizeHalf: 18, Color: "334155"})))
	}

	sb.WriteString(`<w:tbl><w:tblPr>`)
	sb.WriteString(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, docxContentWidthDxa))
	sb.WriteString(docxTableBordersXML("", 0))
	sb.WriteString(`<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="60" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="60" w:type="dxa"/></w:tblCellMar>`)
	sb.WriteString(`</w:tblPr>`)
	sb.WriteString(docxTblGridXML(halfW, halfW))

	sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
	sb.WriteString(docxCellXML(docxCellOpts{Width: halfW, VAlign: "top", NoBorders: true}, leftCell.String()))
	sb.WriteString(docxCellXML(docxCellOpts{Width: halfW, VAlign: "top", NoBorders: true}, rightCell.String()))
	sb.WriteString(`</w:tr>`)

	sb.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
	sb.WriteString(docxCellXML(docxCellOpts{Width: docxContentWidthDxa, GridSpan: 2, VAlign: "top", NoBorders: true}, row2Cell.String()))
	sb.WriteString(`</w:tr>`)
	sb.WriteString(`</w:tbl>`)
}
