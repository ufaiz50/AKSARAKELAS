package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

const notificationInsertBatchSize = 200

type notificationRepository struct {
	DB database.Database
}

func NewNotificationRepository(db database.Database) *notificationRepository {
	return &notificationRepository{DB: db}
}

// NotificationPayload describes the content of an in-app notification fan-out event.
type NotificationPayload struct {
	Category   string
	Title      string
	Body       string
	EntityType string
	EntityID   string
	ActionURL  string
	Metadata   map[string]any
}

type notificationRecipient struct {
	UserID string
	Role   string
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}

func marshalOptionalMetadataJSON(meta map[string]any) *string {
	if len(meta) == 0 {
		return nil
	}
	b, err := json.Marshal(meta)
	if err != nil || len(b) == 0 || string(b) == "null" || string(b) == "{}" {
		return nil
	}
	s := string(b)
	return &s
}

func insertNotificationsBestEffort(
	db database.Database,
	schoolID string,
	recipients []notificationRecipient,
	payload NotificationPayload,
) {
	schoolID = strings.TrimSpace(schoolID)
	if db == nil || !isValidUUID(schoolID) || len(recipients) == 0 {
		return
	}
	category := strings.ToLower(strings.TrimSpace(payload.Category))
	if !models.IsValidNotificationCategory(category) {
		category = models.NotificationCategorySystem
	}
	title := truncateRunes(payload.Title, 180)
	if title == "" {
		return
	}
	body := strings.TrimSpace(payload.Body)
	actionURL := truncateRunes(payload.ActionURL, 255)

	var entityTypePtr *string
	if et := truncateRunes(payload.EntityType, 50); et != "" {
		entityTypePtr = &et
	}
	var entityIDPtr *string
	if eid := strings.TrimSpace(payload.EntityID); isValidUUID(eid) {
		entityIDPtr = &eid
	}
	metaPtr := marshalOptionalMetadataJSON(payload.Metadata)
	now := time.Now().UTC()

	// Deduplicate by recipient user_id while preserving deterministic order.
	seen := make(map[string]struct{}, len(recipients))
	rows := make([]models.Notification, 0, len(recipients))
	for _, rec := range recipients {
		uid := strings.TrimSpace(rec.UserID)
		if !isValidUUID(uid) {
			continue
		}
		if _, dup := seen[uid]; dup {
			continue
		}
		seen[uid] = struct{}{}
		role := strings.ToLower(strings.TrimSpace(rec.Role))
		if role == "" {
			role = auth.RoleSiswa
		}
		rows = append(rows, models.Notification{
			UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: uuid.NewString()},
			SchoolID:        schoolID,
			RecipientUserID: uid,
			RecipientRole:   truncateRunes(role, 30),
			Category:        category,
			Title:           title,
			Body:            body,
			EntityType:      entityTypePtr,
			EntityID:        entityIDPtr,
			ActionURL:       actionURL,
			MetadataJSON:    metaPtr,
			IsRead:          false,
			CreatedAt:       now,
		})
	}
	if len(rows) == 0 {
		return
	}

	for start := 0; start < len(rows); start += notificationInsertBatchSize {
		end := start + notificationInsertBatchSize
		if end > len(rows) {
			end = len(rows)
		}
		batch := rows[start:end]
		if err := db.Create(&batch).Error; err != nil {
			log.Printf("WARN: best-effort notification batch insert failed (school_id=%s category=%s count=%d): %v",
				schoolID, category, len(batch), err)
		}
	}
}

// NotifyClassLearnersAndParents fans out a notification to all enrolled students (with user_id)
// in (schoolID, classID) and optionally their linked parents. Best-effort: never fails caller flows.
func NotifyClassLearnersAndParents(
	db database.Database,
	schoolID, classID string,
	includeParents bool,
	payload NotificationPayload,
) {
	schoolID = strings.TrimSpace(schoolID)
	classID = strings.TrimSpace(classID)
	if db == nil || !isValidUUID(schoolID) || !isValidUUID(classID) {
		return
	}

	enrolledMap := loadEnrolledClassStudentSet(db, schoolID, classID)
	if len(enrolledMap) == 0 {
		return
	}

	studentIDs := make([]string, 0, len(enrolledMap))
	recipients := make([]notificationRecipient, 0, len(enrolledMap)*2)
	for sid, st := range enrolledMap {
		studentIDs = append(studentIDs, sid)
		if st.UserID != nil && isValidUUID(*st.UserID) {
			recipients = append(recipients, notificationRecipient{
				UserID: strings.TrimSpace(*st.UserID),
				Role:   auth.RoleSiswa,
			})
		}
	}

	if includeParents && len(studentIDs) > 0 {
		var links []models.ParentStudentLink
		if err := db.Model(&models.ParentStudentLink{}).
			Where("school_id = ? AND student_id IN ?", schoolID, studentIDs).
			Find(&links).Error; err == nil {
			for _, lk := range links {
				if isValidUUID(lk.ParentUserID) {
					recipients = append(recipients, notificationRecipient{
						UserID: strings.TrimSpace(lk.ParentUserID),
						Role:   auth.RoleOrangTua,
					})
				}
			}
		}
	}

	insertNotificationsBestEffort(db, schoolID, recipients, payload)
}

// NotifyStudentAndParents fans out a notification to a single student (if linked to a user account)
// and optionally all parents linked in parent_student_links. Best-effort: never fails caller flows.
func NotifyStudentAndParents(
	db database.Database,
	schoolID, studentID string,
	includeParents bool,
	payload NotificationPayload,
) {
	schoolID = strings.TrimSpace(schoolID)
	studentID = strings.TrimSpace(studentID)
	if db == nil || !isValidUUID(schoolID) || !isValidUUID(studentID) {
		return
	}

	recipients := make([]notificationRecipient, 0, 4)

	var st models.Student
	if err := db.Where("id = ? AND school_id = ?", studentID, schoolID).First(&st).Error(); err == nil {
		if st.UserID != nil && isValidUUID(*st.UserID) {
			recipients = append(recipients, notificationRecipient{
				UserID: strings.TrimSpace(*st.UserID),
				Role:   auth.RoleSiswa,
			})
		}
	}

	if includeParents {
		var links []models.ParentStudentLink
		if err := db.Model(&models.ParentStudentLink{}).
			Where("school_id = ? AND student_id = ?", schoolID, studentID).
			Find(&links).Error; err == nil {
			for _, lk := range links {
				if isValidUUID(lk.ParentUserID) {
					recipients = append(recipients, notificationRecipient{
						UserID: strings.TrimSpace(lk.ParentUserID),
						Role:   auth.RoleOrangTua,
					})
				}
			}
		}
	}

	insertNotificationsBestEffort(db, schoolID, recipients, payload)
}

// NotifySchoolAdmins fans out an in-app notification to all active school admins
// within schoolID. Best-effort: never fails caller flows.
func NotifySchoolAdmins(
	db database.Database,
	schoolID string,
	payload NotificationPayload,
) {
	schoolID = strings.TrimSpace(schoolID)
	if db == nil || !isValidUUID(schoolID) {
		return
	}
	var admins []models.User
	if err := db.Model(&models.User{}).
		Where("school_id = ? AND role = ?", schoolID, auth.RoleAdmin).
		Find(&admins).Error; err != nil || len(admins) == 0 {
		return
	}
	recipients := make([]notificationRecipient, 0, len(admins))
	for _, u := range admins {
		if isValidUUID(u.ID) {
			recipients = append(recipients, notificationRecipient{
				UserID: strings.TrimSpace(u.ID),
				Role:   auth.RoleAdmin,
			})
		}
	}
	insertNotificationsBestEffort(db, schoolID, recipients, payload)
}

func requireNotificationUserActor(db database.Database, c *gin.Context, requireSchool bool) (ActorContext, bool) {
	actor, ok := resolveActor(db, c)
	if !ok {
		return ActorContext{}, false
	}
	// Strictly reject student session tokens (cbt_exam, lms_class, lms_assignment).
	if strings.TrimSpace(actor.TokenScope) != "" || strings.TrimSpace(actor.SessionID) != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa tidak memiliki izin mengakses endpoint ini"})
		return ActorContext{}, false
	}
	if !isValidUUID(actor.UserID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "user identity is required"})
		return ActorContext{}, false
	}
	if (requireSchool || actor.Role != auth.RoleSuperAdmin) && (actor.SchoolID == nil || !isValidUUID(*actor.SchoolID)) {
		c.JSON(http.StatusForbidden, gin.H{"error": "school context is required"})
		return ActorContext{}, false
	}
	return actor, true
}

// ListNotifications handles GET /api/v1/notifications?unread_only=false&limit=20&offset=0
func (r *notificationRepository) ListNotifications(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := requireNotificationUserActor(ctxDB, c, false)
	if !ok {
		return
	}

	unreadOnly := false
	if raw := strings.ToLower(strings.TrimSpace(c.Query("unread_only"))); raw == "true" || raw == "1" {
		unreadOnly = true
	}

	limit := 20
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "limit must be an integer between 1 and 100"})
			return
		}
		limit = v
	}
	offset := 0
	if raw := strings.TrimSpace(c.Query("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "offset must be a non-negative integer"})
			return
		}
		offset = v
	}

	baseQ := func() *gorm.DB {
		q := ctxDB.Model(&models.Notification{}).Where("recipient_user_id = ?", actor.UserID)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		return q
	}

	var unreadCount int64
	if err := baseQ().Where("is_read = ?", false).Count(&unreadCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count unread notifications"})
		return
	}

	filteredCountQ := baseQ()
	if unreadOnly {
		filteredCountQ = filteredCountQ.Where("is_read = ?", false)
	}
	var total int64
	if err := filteredCountQ.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count notifications"})
		return
	}

	listQ := baseQ()
	if unreadOnly {
		listQ = listQ.Where("is_read = ?", false)
	}
	var items []models.Notification
	if err := listQ.Order("created_at desc, id desc").Offset(offset).Limit(limit).Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load notifications"})
		return
	}

	// Ensure deterministic newest-first order and safe pagination when backed by drivers
	// that ignore ORDER BY / LIMIT / OFFSET (e.g. in-memory test harness).
	sort.Slice(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID > items[j].ID
	})
	if len(items) > limit || (offset > 0 && int64(len(items)) == total && total > 0) {
		if offset >= len(items) {
			items = []models.Notification{}
		} else {
			end := offset + limit
			if end > len(items) {
				end = len(items)
			}
			items = items[offset:end]
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"offset":       offset,
			"limit":        limit,
			"total":        total,
			"unread_count": unreadCount,
		},
	})
}

// MarkNotificationRead handles PUT /api/v1/notifications/:id/read
func (r *notificationRepository) MarkNotificationRead(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := requireNotificationUserActor(ctxDB, c, false)
	if !ok {
		return
	}

	notifID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(notifID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "notification not found"})
		return
	}

	var notif models.Notification
	q := ctxDB.Where("id = ? AND recipient_user_id = ?", notifID, actor.UserID)
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&notif).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "notification not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load notification"})
		return
	}

	if !notif.IsRead {
		now := time.Now().UTC()
		res := updateModelWhere(
			ctxDB,
			&models.Notification{},
			"id = ? AND school_id = ? AND recipient_user_id = ?",
			[]interface{}{notif.ID, notif.SchoolID, actor.UserID},
			map[string]interface{}{
				"is_read": true,
				"read_at": &now,
			},
		)
		if res != nil && res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark notification as read"})
			return
		}
		notif.IsRead = true
		notif.ReadAt = &now
	}

	c.JSON(http.StatusOK, gin.H{"data": notif})
}

// MarkAllNotificationsRead handles PUT /api/v1/notifications/read-all
func (r *notificationRepository) MarkAllNotificationsRead(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := requireNotificationUserActor(ctxDB, c, false)
	if !ok {
		return
	}

	now := time.Now().UTC()
	whereSQL := "recipient_user_id = ? AND is_read = ?"
	args := []interface{}{actor.UserID, false}
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		whereSQL = "school_id = ? AND recipient_user_id = ? AND is_read = ?"
		args = []interface{}{strings.TrimSpace(*actor.SchoolID), actor.UserID, false}
	}

	res := updateModelWhere(
		ctxDB,
		&models.Notification{},
		whereSQL,
		args,
		map[string]interface{}{
			"is_read": true,
			"read_at": &now,
		},
	)
	if res != nil && res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark notifications as read"})
		return
	}

	var updated int64
	if res != nil {
		updated = res.RowsAffected
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"updated":      updated,
			"unread_count": 0,
		},
	})
}

type registerFCMTokenRequest struct {
	Platform    string `json:"platform" binding:"required"`
	FCMToken    string `json:"fcm_token" binding:"required"`
	DeviceLabel string `json:"device_label"`
}

// RegisterFCMToken handles POST /api/v1/devices/fcm-token
func (r *notificationRepository) RegisterFCMToken(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := requireNotificationUserActor(ctxDB, c, true)
	if !ok {
		return
	}

	var req registerFCMTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	platform := strings.ToLower(strings.TrimSpace(req.Platform))
	if !models.IsValidDevicePlatform(platform) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "platform must be one of android, ios, web"})
		return
	}
	token := strings.TrimSpace(req.FCMToken)
	if token == "" || len(token) > 512 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "fcm_token is required (max 512 chars)"})
		return
	}
	label := truncateRunes(req.DeviceLabel, 120)
	schoolID := strings.TrimSpace(*actor.SchoolID)
	now := time.Now().UTC()

	var (
		saved   models.UserDeviceToken
		created bool
	)
	txErr := ctxDB.Transaction(func(tx database.Database) error {
		// F4-SEC-07 (UU PDP): On a shared physical device, immediately revoke any
		// active token rows owned by other users before upserting the caller's token.
		revokeRes := updateModelWhere(
			tx,
			&models.UserDeviceToken{},
			"fcm_token = ? AND user_id <> ? AND revoked_at IS NULL",
			[]interface{}{token, actor.UserID},
			map[string]interface{}{
				"revoked_at": &now,
				"updated_at": now,
			},
		)
		if revokeRes != nil && revokeRes.Error != nil {
			return revokeRes.Error
		}

		var existing models.UserDeviceToken
		err := tx.Where("school_id = ? AND user_id = ? AND fcm_token = ? AND revoked_at IS NULL",
			schoolID, actor.UserID, token).First(&existing).Error()
		if err == nil {
			res := updateModelWhere(
				tx,
				&models.UserDeviceToken{},
				"id = ? AND school_id = ? AND user_id = ?",
				[]interface{}{existing.ID, schoolID, actor.UserID},
				map[string]interface{}{
					"platform":     platform,
					"device_label": label,
					"last_seen_at": now,
					"updated_at":   now,
				},
			)
			if res != nil && res.Error != nil {
				return res.Error
			}
			existing.Platform = platform
			existing.DeviceLabel = label
			existing.LastSeenAt = now
			existing.UpdatedAt = now
			saved = existing
			created = false
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		rec := models.UserDeviceToken{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
			SchoolID:       schoolID,
			UserID:         actor.UserID,
			Platform:       platform,
			FCMToken:       token,
			DeviceLabel:    label,
			LastSeenAt:     now,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := tx.Create(&rec).Error; err != nil {
			return err
		}
		saved = rec
		created = true
		return nil
	})
	if txErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to register device token"})
		return
	}
	if created {
		c.JSON(http.StatusCreated, gin.H{"data": saved})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": saved})
}

type revokeFCMTokenRequest struct {
	FCMToken string `json:"fcm_token"`
}

// RevokeFCMToken handles DELETE /api/v1/devices/fcm-token
func (r *notificationRepository) RevokeFCMToken(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := requireNotificationUserActor(ctxDB, c, true)
	if !ok {
		return
	}

	token := strings.TrimSpace(c.Query("fcm_token"))
	if token == "" {
		var req revokeFCMTokenRequest
		_ = c.ShouldBindJSON(&req)
		token = strings.TrimSpace(req.FCMToken)
	}
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "fcm_token is required"})
		return
	}

	schoolID := strings.TrimSpace(*actor.SchoolID)
	now := time.Now().UTC()
	res := updateModelWhere(
		ctxDB,
		&models.UserDeviceToken{},
		"school_id = ? AND user_id = ? AND fcm_token = ? AND revoked_at IS NULL",
		[]interface{}{schoolID, actor.UserID, token},
		map[string]interface{}{
			"revoked_at": &now,
			"updated_at": now,
		},
	)
	if res != nil && res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to revoke device token"})
		return
	}

	var revoked int64
	if res != nil {
		revoked = res.RowsAffected
	}
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"revoked": revoked,
		},
	})
}
