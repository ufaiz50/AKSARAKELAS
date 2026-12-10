package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/storage"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func buildValidDOCXBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w1, err := zw.Create("[Content_Types].xml")
	assert.NoError(t, err)
	_, _ = w1.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`))
	w2, err := zw.Create("word/document.xml")
	assert.NoError(t, err)
	_, _ = w2.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body/></w:document>`))
	assert.NoError(t, zw.Close())
	return buf.Bytes()
}

func buildMediaUploadReq(t *testing.T, fields map[string]string, filename string, data []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		assert.NoError(t, mw.WriteField(k, v))
	}
	part, err := mw.CreateFormFile("file", filename)
	assert.NoError(t, err)
	_, err = part.Write(data)
	assert.NoError(t, err)
	assert.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req
}

type fakeS3MediaDriver struct {
	*memStorageDriver
}

func (f *fakeS3MediaDriver) PresignedGetURL(_ context.Context, key string, expiry time.Duration) (string, error) {
	return "https://r2.aksarakelas.example/" + key + "?X-Amz-Expires=" + expiry.String(), nil
}

func TestMediaUpload_MagicBytesSecurityAndSizeLimits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, ids := seedFase1TwoSchoolStore()
	db := newFase1TestDB(store)
	drv := newMemStorageDriver()
	repo := &mediaRepository{DB: db, Storage: drv, DriverName: "filesystem"}
	sA := ids["schoolA"]

	upload := func(role, userID, scope, ownerType, ownerID, filename string, content []byte) *httptest.ResponseRecorder {
		fields := map[string]string{"scope": scope}
		if ownerType != "" {
			fields["owner_entity_type"] = ownerType
		}
		if ownerID != "" {
			fields["owner_entity_id"] = ownerID
		}
		req := buildMediaUploadReq(t, fields, filename, content)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("role", role)
		c.Set("user_id", userID)
		c.Set("username", "tester")
		c.Set("school_id", &sA)
		repo.Upload(c)
		return w
	}

	// 1. Reject dangerous extensions & disguised markup with 415
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`)
	htmlBytes := []byte(`<!DOCTYPE html><html><script>alert(1)</script></html>`)
	jsBytes := []byte(`console.log("pwned");`)

	assert.Equal(t, http.StatusUnsupportedMediaType, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeSchoolLogo, "", "", "logo.svg", svgBytes).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeSchoolLogo, "", "", "page.html", htmlBytes).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeSchoolLogo, "", "", "evil.js", jsBytes).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeSchoolLogo, "", "", "disguised.png", svgBytes).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeSchoolLogo, "", "", "fake.pdf", htmlBytes).Code)
	assert.Equal(t, http.StatusUnsupportedMediaType, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeCoverDocx, "", "", "fake.docx", []byte("not a zip")).Code)

	// 2. Reject oversized image (> 5 MB) -> 413
	bigPNG := append(append([]byte(nil), testPNGBytes...), make([]byte, mediaMaxImageBytes+10)...)
	assert.Equal(t, http.StatusRequestEntityTooLarge, upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeSchoolLogo, "", "", "huge.png", bigPNG).Code)

	// 3. Scope RBAC enforcement: siswa cannot upload school_logo -> 403
	assert.Equal(t, http.StatusForbidden, upload(auth.RoleSiswa, ids["siswaUserA1"], models.MediaScopeSchoolLogo, "", "", "logo.png", testPNGBytes).Code)

	// 4. Valid PNG, PDF, and DOCX uploads succeed -> 201 + UUID key + SHA-256
	wPNG := upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeStudentPhoto, "student", ids["studentA1"], "../../../../etc/passwd.png", testPNGBytes)
	assert.Equal(t, http.StatusCreated, wPNG.Code, wPNG.Body.String())
	var pngResp struct {
		Data models.MediaObject `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wPNG.Body.Bytes(), &pngResp))
	assert.Len(t, pngResp.Data.SHA256, 64)
	assert.Equal(t, "image/png", pngResp.Data.MimeType)
	assert.NotContains(t, pngResp.Data.ObjectKey, "..")
	assert.Contains(t, pngResp.Data.ObjectKey, sA+"/student_photo/")

	pdfBytes := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF")
	wPDF := upload(auth.RoleGuruMapel, ids["guruMapelA"], models.MediaScopeLMSMaterial, "class", ids["classA1"], "modul.pdf", pdfBytes)
	assert.Equal(t, http.StatusCreated, wPDF.Code, wPDF.Body.String())

	docxBytes := buildValidDOCXBytes(t)
	wDOCX := upload(auth.RoleAdmin, ids["adminA"], models.MediaScopeCoverDocx, "", "", "cover.docx", docxBytes)
	assert.Equal(t, http.StatusCreated, wDOCX.Code, wDOCX.Body.String())
}

func TestMediaStreamAndPresign_AuthzAndTraversal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, ids := seedFase1TwoSchoolStore()
	db := newFase1TestDB(store)
	memDrv := newMemStorageDriver()
	s3Drv := &fakeS3MediaDriver{memStorageDriver: memDrv}
	repoFS := &mediaRepository{DB: db, Storage: memDrv, DriverName: "filesystem"}
	repoS3 := &mediaRepository{DB: db, Storage: s3Drv, DriverName: "r2"}

	sA, sB := ids["schoolA"], ids["schoolB"]
	studentA1 := ids["studentA1"]
	mediaID := "90000000-0000-0000-0000-000000000001"
	key := sA + "/student_photo/" + mediaID + ".png"
	memDrv.objects[key] = testPNGBytes
	store.mediaObjects = append(store.mediaObjects, models.MediaObject{
		UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: mediaID},
		SchoolID:        sA,
		Scope:           models.MediaScopeStudentPhoto,
		OwnerEntityType: "student",
		OwnerEntityID:   &studentA1,
		StorageDriver:   "filesystem",
		ObjectKey:       key,
		OriginalName:    "foto.png",
		MimeType:        "image/png",
		SizeBytes:       int64(len(testPNGBytes)),
		SHA256:          "abc",
	})

	callStream := func(repo *mediaRepository, role, userID string, schoolID *string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/media/"+mediaID+"/stream", nil)
		c.Params = gin.Params{{Key: "id", Value: mediaID}}
		c.Set("role", role)
		c.Set("user_id", userID)
		c.Set("school_id", schoolID)
		repo.Stream(c)
		return w
	}

	// Owner siswaA1 can stream with nosniff header
	wOwn := callStream(repoFS, auth.RoleSiswa, ids["siswaUserA1"], &sA)
	assert.Equal(t, http.StatusOK, wOwn.Code)
	assert.Equal(t, "nosniff", wOwn.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, testPNGBytes, wOwn.Body.Bytes())

	// Linked parent orangTuaA1 can stream
	wParent := callStream(repoFS, auth.RoleOrangTua, ids["orangTuaA1"], &sA)
	assert.Equal(t, http.StatusOK, wParent.Code)

	// Unlinked user in same school (guruMapelA2 only assigned to classA2) -> 404 anti-IDOR
	wIntraIDOR := callStream(repoFS, auth.RoleGuruMapel, ids["guruMapelA2"], &sA)
	assert.Equal(t, http.StatusNotFound, wIntraIDOR.Code)

	// Cross-school adminB -> 404 anti-IDOR
	wCross := callStream(repoFS, auth.RoleAdmin, ids["adminB"], &sB)
	assert.Equal(t, http.StatusNotFound, wCross.Code)

	// Presign on filesystem falls back to stream_url and clamps TTL <= 900s
	wPreFS := httptest.NewRecorder()
	cPreFS, _ := gin.CreateTestContext(wPreFS)
	cPreFS.Request = httptest.NewRequest(http.MethodGet, "/api/v1/media/"+mediaID+"/presign?ttl=99999", nil)
	cPreFS.Params = gin.Params{{Key: "id", Value: mediaID}}
	cPreFS.Set("role", auth.RoleAdmin)
	cPreFS.Set("user_id", ids["adminA"])
	cPreFS.Set("school_id", &sA)
	repoFS.Presign(cPreFS)
	assert.Equal(t, http.StatusOK, wPreFS.Code)
	assert.Contains(t, wPreFS.Body.String(), `"stream_url":"/api/v1/media/`+mediaID+`/stream"`)
	assert.Contains(t, wPreFS.Body.String(), `"expires_in":900`)

	// Presign on S3/R2 returns signed URL with clamped TTL
	wPreS3 := httptest.NewRecorder()
	cPreS3, _ := gin.CreateTestContext(wPreS3)
	cPreS3.Request = httptest.NewRequest(http.MethodGet, "/api/v1/media/"+mediaID+"/presign?ttl=300", nil)
	cPreS3.Params = gin.Params{{Key: "id", Value: mediaID}}
	cPreS3.Set("role", auth.RoleAdmin)
	cPreS3.Set("user_id", ids["adminA"])
	cPreS3.Set("school_id", &sA)
	repoS3.Presign(cPreS3)
	assert.Equal(t, http.StatusOK, wPreS3.Code)
	assert.Contains(t, wPreS3.Body.String(), `"url":"https://r2.aksarakelas.example/`)
	assert.Contains(t, wPreS3.Body.String(), `"expires_in":300`)

	// Filesystem driver rejects path traversal keys
	fsDrv := storage.NewFilesystem(t.TempDir())
	for _, badKey := range []string{"../secret.txt", "../../etc/passwd", "/etc/passwd", "a\\..\\b", "bad\x00key.png"} {
		err := fsDrv.Put(context.Background(), badKey, bytes.NewReader([]byte("x")), 1, "text/plain")
		assert.Error(t, err, "expected traversal key %q to fail", badKey)
		rc, openErr := fsDrv.Open(context.Background(), badKey)
		assert.Error(t, openErr)
		if rc != nil {
			_, _ = io.ReadAll(rc)
			_ = rc.Close()
		}
	}
}
