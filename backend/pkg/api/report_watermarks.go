package api

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxWatermarkBytes = 8 << 20 // 8 MB

type reportWatermarkRepository struct {
	DB database.Database
}

func NewReportWatermarkRepository(db database.Database) *reportWatermarkRepository {
	return &reportWatermarkRepository{DB: db}
}

type watermarkClassRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type watermarkResponse struct {
	models.ReportWatermark
	ClassIDs []string            `json:"class_ids"`
	Classes  []watermarkClassRef `json:"classes"`
}

type watermarkInput struct {
	Name      string   `json:"name" form:"name"`
	ImageData string   `json:"image_data"`
	ClassIDs  []string `json:"class_ids" form:"class_ids"`
	SchoolID  *string  `json:"school_id"`
}

func (r *reportWatermarkRepository) buildResponses(wms []models.ReportWatermark) []watermarkResponse {
	out := make([]watermarkResponse, 0, len(wms))
	idx := map[string]int{}
	ids := make([]string, 0, len(wms))
	for i, w := range wms {
		out = append(out, watermarkResponse{ReportWatermark: w, ClassIDs: []string{}, Classes: []watermarkClassRef{}})
		idx[w.ID] = i
		ids = append(ids, w.ID)
	}
	if len(ids) == 0 {
		return out
	}
	var classes []models.Class
	r.DB.Where("cover_watermark_id IN ?", ids).Find(&classes)
	for _, cl := range classes {
		if cl.CoverWatermarkID == nil {
			continue
		}
		if i, ok := idx[*cl.CoverWatermarkID]; ok {
			out[i].ClassIDs = append(out[i].ClassIDs, cl.ID)
			out[i].Classes = append(out[i].Classes, watermarkClassRef{ID: cl.ID, Name: cl.Name})
		}
	}
	return out
}

func (r *reportWatermarkRepository) ListWatermarks(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	var wms []models.ReportWatermark
	q := r.DB.Where("1 = 1")
	if schoolID != nil {
		q = r.DB.Where("school_id = ?", *schoolID)
	} else if role != "super_admin" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing school context"})
		return
	}
	if res := q.Order("created_at asc").Find(&wms); res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": r.buildResponses(wms)})
}

func parseWatermarkInput(c *gin.Context) (watermarkInput, error) {
	var in watermarkInput
	ct := c.GetHeader("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		in.Name = strings.TrimSpace(c.PostForm("name"))
		for _, v := range c.PostFormArray("class_ids") {
			for _, p := range strings.Split(v, ",") {
				if p = strings.TrimSpace(p); p != "" {
					in.ClassIDs = append(in.ClassIDs, p)
				}
			}
		}
		if sid := strings.TrimSpace(c.PostForm("school_id")); sid != "" {
			in.SchoolID = &sid
		}
		fh, err := c.FormFile("file")
		if err == nil {
			if fh.Size > maxWatermarkBytes {
				return in, fmt.Errorf("file too large (max 8MB)")
			}
			f, err := fh.Open()
			if err != nil {
				return in, err
			}
			defer f.Close()
			raw, err := io.ReadAll(io.LimitReader(f, maxWatermarkBytes+1))
			if err != nil {
				return in, err
			}
			mime := http.DetectContentType(raw)
			if mime != "image/png" && mime != "image/jpeg" {
				return in, fmt.Errorf("only PNG or JPEG images allowed")
			}
			in.ImageData = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
		}
		return in, nil
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		return in, err
	}
	in.Name = strings.TrimSpace(in.Name)
	return in, nil
}

func validWatermarkDataURL(s string) bool {
	if !strings.HasPrefix(s, "data:image/png;base64,") && !strings.HasPrefix(s, "data:image/jpeg;base64,") {
		return false
	}
	idx := strings.Index(s, ",")
	raw, err := base64.StdEncoding.DecodeString(s[idx+1:])
	if err != nil || len(raw) > maxWatermarkBytes {
		return false
	}
	mime := http.DetectContentType(raw)
	return mime == "image/png" || mime == "image/jpeg"
}

func (r *reportWatermarkRepository) CreateWatermark(c *gin.Context) {
	in, err := parseWatermarkInput(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, in.SchoolID)
	if !ok {
		return
	}
	if in.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	if !validWatermarkDataURL(in.ImageData) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid PNG/JPEG image (file or image_data) is required"})
		return
	}
	wm := models.ReportWatermark{SchoolID: schoolID, Name: in.Name, ImageData: in.ImageData}
	err = r.DB.Transaction(func(tx database.Database) error {
		if res := tx.Create(&wm); res.Error != nil {
			return res.Error
		}
		if len(in.ClassIDs) > 0 {
			return setWatermarkClasses(tx, *schoolID, wm.ID, in.ClassIDs)
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": r.buildResponses([]models.ReportWatermark{wm})[0]})
}

func setWatermarkClasses(tx database.Database, schoolID, wmID string, classIDs []string) error {
	return tx.Model(&models.Class{}).
		Where("school_id = ? AND id IN ?", schoolID, classIDs).
		Update("cover_watermark_id", wmID).Error
}

func (r *reportWatermarkRepository) findOwned(c *gin.Context) (*models.ReportWatermark, bool) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return nil, false
	}
	var wm models.ReportWatermark
	q := r.DB.Where("id = ?", c.Param("id"))
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&wm).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "watermark not found"})
		return nil, false
	}
	return &wm, true
}

func (r *reportWatermarkRepository) UpdateWatermark(c *gin.Context) {
	wm, ok := r.findOwned(c)
	if !ok {
		return
	}
	var in struct {
		Name      *string   `json:"name"`
		ImageData *string   `json:"image_data"`
		ClassIDs  *[]string `json:"class_ids"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if in.ImageData != nil && *in.ImageData != "" && !validWatermarkDataURL(*in.ImageData) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image_data"})
		return
	}
	schoolID := *wm.SchoolID
	err := r.DB.Transaction(func(tx database.Database) error {
		updates := map[string]interface{}{}
		if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
			updates["name"] = strings.TrimSpace(*in.Name)
		}
		if in.ImageData != nil && *in.ImageData != "" {
			updates["image_data"] = *in.ImageData
		}
		if len(updates) > 0 {
			if res := tx.Model(&models.ReportWatermark{}).Where("id = ?", wm.ID).Updates(updates); res.Error != nil {
				return res.Error
			}
		}
		if in.ClassIDs != nil {
			if res := tx.Model(&models.Class{}).
				Where("school_id = ? AND cover_watermark_id = ?", schoolID, wm.ID).
				Update("cover_watermark_id", gorm.Expr("NULL")); res.Error != nil {
				return res.Error
			}
			if len(*in.ClassIDs) > 0 {
				return setWatermarkClasses(tx, schoolID, wm.ID, *in.ClassIDs)
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var fresh models.ReportWatermark
	r.DB.Where("id = ?", wm.ID).First(&fresh)
	c.JSON(http.StatusOK, gin.H{"data": r.buildResponses([]models.ReportWatermark{fresh})[0]})
}

func (r *reportWatermarkRepository) DeleteWatermark(c *gin.Context) {
	wm, ok := r.findOwned(c)
	if !ok {
		return
	}
	err := r.DB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.Class{}, "cover_watermark_id = ?", []interface{}{wm.ID}, map[string]interface{}{"cover_watermark_id": nil}); res != nil && res.Error != nil {
			return res.Error
		}
		if err := tx.Delete(&models.ReportWatermark{}, "id = ?", wm.ID).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   wm.SchoolID,
			Action:     "report_watermark_deleted",
			EntityType: "report_watermark",
			EntityID:   wm.ID,
			BeforeJSON: auditJSON(map[string]any{"id": wm.ID, "name": wm.Name}),
		})
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "watermark deleted"})
}
