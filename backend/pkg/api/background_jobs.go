package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/jobs"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/storage"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	bgJobQueueKey           = "ak:jobs:queue"
	bgJobDefaultWorkers     = 2
	bgJobMinWorkers         = 1
	bgJobMaxWorkers         = 4
	bgJobStuckTimeout       = 15 * time.Minute
	bgJobDefaultPoll        = 2 * time.Second
	bgJobArtifactRetention  = 24 * time.Hour
	bgJobMaxActivePerSchool = 3
	bgJobCleanupInterval    = 15 * time.Minute
)

var errTooManyActiveExportJobs = errors.New("too many active export jobs for school")

// WorkerConcurrencyFromEnv reads JOB_WORKER_CONCURRENCY, defaulting to 2 and
// hard-clamping to [1, 4] to bound PDF/ZIP memory and CPU usage.
func WorkerConcurrencyFromEnv() int {
	raw := strings.TrimSpace(os.Getenv("JOB_WORKER_CONCURRENCY"))
	if raw == "" {
		return bgJobDefaultWorkers
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return bgJobDefaultWorkers
	}
	if n < bgJobMinWorkers {
		return bgJobMinWorkers
	}
	if n > bgJobMaxWorkers {
		return bgJobMaxWorkers
	}
	return n
}

type ReportZipExportPayload struct {
	Scope        string `json:"scope"`
	ClassID      string `json:"class_id,omitempty"`
	AcademicYear string `json:"academic_year"`
	Semester     int    `json:"semester"`
	Paper        string `json:"paper,omitempty"`
}

type LegerExcelExportPayload struct {
	ClassID      string `json:"class_id"`
	AcademicYear string `json:"academic_year"`
	Semester     int    `json:"semester"`
}

type backgroundJobResponse struct {
	ID              string         `json:"id"`
	SchoolID        string         `json:"school_id"`
	CreatedByUserID string         `json:"created_by_user_id"`
	JobType         string         `json:"job_type"`
	Status          string         `json:"status"`
	Progress        int16          `json:"progress"`
	Payload         any            `json:"payload,omitempty"`
	ResultMediaID   *string        `json:"result_media_id,omitempty"`
	ResultMeta      map[string]any `json:"result_meta,omitempty"`
	DownloadURL     string         `json:"download_url,omitempty"`
	PresignURL      string         `json:"presign_url,omitempty"`
	ErrorMessage    string         `json:"error_message,omitempty"`
	Attempts        int16          `json:"attempts"`
	MaxAttempts     int16          `json:"max_attempts"`
	StartedAt       *time.Time     `json:"started_at,omitempty"`
	FinishedAt      *time.Time     `json:"finished_at,omitempty"`
	ExpiresAt       *time.Time     `json:"expires_at,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

func toBackgroundJobResponse(job models.BackgroundJob) backgroundJobResponse {
	resp := backgroundJobResponse{
		ID:              job.ID,
		SchoolID:        job.SchoolID,
		CreatedByUserID: job.CreatedByUserID,
		JobType:         job.JobType,
		Status:          job.Status,
		Progress:        job.Progress,
		ResultMediaID:   job.ResultMediaID,
		ErrorMessage:    job.ErrorMessage,
		Attempts:        job.Attempts,
		MaxAttempts:     job.MaxAttempts,
		StartedAt:       job.StartedAt,
		FinishedAt:      job.FinishedAt,
		ExpiresAt:       job.ExpiresAt,
		CreatedAt:       job.CreatedAt,
		UpdatedAt:       job.UpdatedAt,
	}
	if strings.TrimSpace(job.PayloadJSON) != "" {
		var p any
		if json.Unmarshal([]byte(job.PayloadJSON), &p) == nil {
			resp.Payload = p
		}
	}
	if job.ResultMetaJSON != nil && strings.TrimSpace(*job.ResultMetaJSON) != "" {
		var m map[string]any
		if json.Unmarshal([]byte(*job.ResultMetaJSON), &m) == nil {
			resp.ResultMeta = m
		}
	}
	if job.Status == models.JobStatusCompleted && job.ResultMediaID != nil && strings.TrimSpace(*job.ResultMediaID) != "" {
		mid := strings.TrimSpace(*job.ResultMediaID)
		resp.DownloadURL = "/api/v1/media/" + mid + "/stream"
		resp.PresignURL = "/api/v1/media/" + mid + "/presign"
	}
	return resp
}

// BackgroundJobWorker runs a bounded worker pool that processes queued export
// jobs using optional Redis LPUSH/BRPOP acceleration with automatic PostgreSQL
// FOR UPDATE SKIP LOCKED polling fallback.
type BackgroundJobWorker struct {
	DB           database.Database
	Redis        *redis.Client
	Storage      storage.Driver
	DriverName   string
	Logger       *zap.Logger
	Concurrency  int
	PollInterval time.Duration

	wg sync.WaitGroup
}

func NewBackgroundJobWorker(db database.Database, redisClient *redis.Client, logger *zap.Logger) *BackgroundJobWorker {
	driverName := storage.ActiveDriverName()
	drv, err := storage.NewFromEnv()
	if err != nil {
		if !isReleaseOrProductionMode() || driverName == "filesystem" {
			drv = storage.NewFilesystem("data/uploads")
			driverName = "filesystem"
		}
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &BackgroundJobWorker{
		DB:           db,
		Redis:        redisClient,
		Storage:      drv,
		DriverName:   driverName,
		Logger:       logger,
		Concurrency:  WorkerConcurrencyFromEnv(),
		PollInterval: bgJobDefaultPoll,
	}
}

func (w *BackgroundJobWorker) storageDriver() (storage.Driver, string, error) {
	if w.Storage != nil {
		dn := strings.TrimSpace(w.DriverName)
		if dn == "" {
			dn = storage.ActiveDriverName()
		}
		return w.Storage, dn, nil
	}
	dn := storage.ActiveDriverName()
	drv, err := storage.NewFromEnv()
	if err != nil {
		return nil, dn, err
	}
	return drv, dn, nil
}

// EnqueueNotify pushes a best-effort wakeup hint into Redis when configured.
func (w *BackgroundJobWorker) EnqueueNotify(ctx context.Context, jobID string) {
	if w == nil || w.Redis == nil || strings.TrimSpace(jobID) == "" {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	rctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_ = w.Redis.LPush(rctx, bgJobQueueKey, strings.TrimSpace(jobID)).Err()
}

// RecoverStuckJobs recovers jobs left in "running" state longer than 15 minutes
// (e.g. after an ungraceful process crash).
func RecoverStuckJobs(ctx context.Context, db database.Database, now time.Time) (int, error) {
	if db == nil {
		return 0, nil
	}
	ctxDB := database.WithContext(db, ctx)
	cutoff := now.UTC().Add(-bgJobStuckTimeout)

	var stuck []models.BackgroundJob
	if err := ctxDB.Model(&models.BackgroundJob{}).
		Where("status = ? AND started_at < ?", models.JobStatusRunning, cutoff).
		Find(&stuck).Error; err != nil {
		return 0, err
	}

	recovered := 0
	for _, j := range stuck {
		if j.Attempts < j.MaxAttempts {
			if err := ctxDB.Model(&models.BackgroundJob{}).
				Where("id = ? AND status = ?", j.ID, models.JobStatusRunning).
				Updates(map[string]any{
					"status":     models.JobStatusQueued,
					"started_at": nil,
					"progress":   0,
					"updated_at": now.UTC(),
				}).Error; err == nil {
				recovered++
			}
		} else {
			fin := now.UTC()
			if err := ctxDB.Model(&models.BackgroundJob{}).
				Where("id = ? AND status = ?", j.ID, models.JobStatusRunning).
				Updates(map[string]any{
					"status":        models.JobStatusFailed,
					"error_message": "job timed out while running",
					"finished_at":   fin,
					"updated_at":    fin,
				}).Error; err == nil {
				recovered++
			}
		}
	}
	return recovered, nil
}

// cleanupExpiredExports removes expired export media_objects and their backing
// storage files when background_jobs.expires_at < now (best-effort, non-blocking).
func (w *BackgroundJobWorker) cleanupExpiredExports(ctx context.Context, now time.Time) int {
	if w == nil || w.DB == nil {
		return 0
	}
	if ctx == nil {
		ctx = context.Background()
	}
	cleanCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	ctxDB := database.WithContext(w.DB, cleanCtx)
	var expiredJobs []models.BackgroundJob
	if err := ctxDB.Model(&models.BackgroundJob{}).
		Where("expires_at < ? AND result_media_id IS NOT NULL", now.UTC()).
		Limit(50).
		Find(&expiredJobs).Error; err != nil {
		if w.Logger != nil {
			w.Logger.Warn("failed to query expired export jobs", zap.Error(err))
		}
		return 0
	}
	if len(expiredJobs) == 0 {
		return 0
	}

	drv, _, drvErr := w.storageDriver()
	if drvErr != nil && w.Logger != nil {
		w.Logger.Warn("storage driver unavailable during expired export cleanup", zap.Error(drvErr))
	}

	cleaned := 0
	for _, job := range expiredJobs {
		if cleanCtx.Err() != nil {
			break
		}
		if job.ResultMediaID == nil || strings.TrimSpace(*job.ResultMediaID) == "" {
			continue
		}
		mediaID := strings.TrimSpace(*job.ResultMediaID)

		var media models.MediaObject
		mediaErr := ctxDB.Where("id = ? AND school_id = ?", mediaID, job.SchoolID).First(&media).Error()
		if mediaErr == nil {
			if drv != nil && strings.TrimSpace(media.ObjectKey) != "" {
				if err := drv.Delete(cleanCtx, media.ObjectKey); err != nil && w.Logger != nil {
					w.Logger.Warn("failed to delete expired export object from storage",
						zap.String("job_id", job.ID),
						zap.String("media_id", media.ID),
						zap.Error(err),
					)
				}
			}
			_ = ctxDB.Model(&models.BackgroundJob{}).
				Where("id = ? AND school_id = ?", job.ID, job.SchoolID).
				Updates(map[string]any{
					"result_media_id": nil,
					"updated_at":      now.UTC(),
				}).Error
			if err := ctxDB.Where("id = ? AND school_id = ?", media.ID, media.SchoolID).Delete(&models.MediaObject{}).Error; err != nil && w.Logger != nil {
				w.Logger.Warn("failed to delete expired export media_object row",
					zap.String("job_id", job.ID),
					zap.String("media_id", media.ID),
					zap.Error(err),
				)
			}
			cleaned++
		} else if errors.Is(mediaErr, gorm.ErrRecordNotFound) {
			_ = ctxDB.Model(&models.BackgroundJob{}).
				Where("id = ? AND school_id = ?", job.ID, job.SchoolID).
				Updates(map[string]any{
					"result_media_id": nil,
					"updated_at":      now.UTC(),
				}).Error
		}
	}
	return cleaned
}

// Start launches the bounded worker pool and tracks all goroutines via w.wg
// (and optional external wg). Stops cleanly when ctx is canceled.
func (w *BackgroundJobWorker) Start(ctx context.Context, externalWG ...*sync.WaitGroup) {
	if w == nil || w.DB == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if n, err := RecoverStuckJobs(ctx, w.DB, time.Now().UTC()); err != nil {
		w.Logger.Warn("failed to recover stuck background jobs", zap.Error(err))
	} else if n > 0 {
		w.Logger.Info("recovered stuck background jobs", zap.Int("count", n))
	}

	workers := w.Concurrency
	if workers < bgJobMinWorkers {
		workers = bgJobDefaultWorkers
	}
	if workers > bgJobMaxWorkers {
		workers = bgJobMaxWorkers
	}
	poll := w.PollInterval
	if poll <= 0 {
		poll = bgJobDefaultPoll
	}

	var extWG *sync.WaitGroup
	if len(externalWG) > 0 {
		extWG = externalWG[0]
	}

	for i := 0; i < workers; i++ {
		w.wg.Add(1)
		if extWG != nil {
			extWG.Add(1)
		}
		go func(workerIdx int) {
			defer w.wg.Done()
			if extWG != nil {
				defer extWG.Done()
			}
			var lastCleanup time.Time
			for {
				if ctx.Err() != nil {
					return
				}

				if workerIdx == 0 && (lastCleanup.IsZero() || time.Since(lastCleanup) >= bgJobCleanupInterval) {
					lastCleanup = time.Now().UTC()
					if cleaned := w.cleanupExpiredExports(ctx, lastCleanup); cleaned > 0 && w.Logger != nil {
						w.Logger.Info("cleaned up expired export artifacts", zap.Int("count", cleaned))
					}
				}

				if w.Redis != nil {
					popCtx, cancel := context.WithTimeout(ctx, poll)
					res, err := w.Redis.BRPop(popCtx, poll, bgJobQueueKey).Result()
					cancel()
					if err == nil && len(res) >= 2 && strings.TrimSpace(res[1]) != "" {
						_ = w.ProcessJobByID(ctx, strings.TrimSpace(res[1]))
						continue
					}
					if ctx.Err() != nil {
						return
					}
				}

				processed, err := w.ProcessNextJob(ctx)
				if err != nil && ctx.Err() == nil {
					w.Logger.Warn("background job worker tick error", zap.Int("worker", workerIdx), zap.Error(err))
				}
				if processed {
					continue
				}

				timer := time.NewTimer(poll)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}(i)
	}
}

// Wait blocks until all worker goroutines exit.
func (w *BackgroundJobWorker) Wait() {
	if w == nil {
		return
	}
	w.wg.Wait()
}

func (w *BackgroundJobWorker) claimJob(ctx context.Context, specificID string) (*models.BackgroundJob, error) {
	if w == nil || w.DB == nil {
		return nil, errors.New("background worker database is nil")
	}
	ctxDB := database.WithContext(w.DB, ctx)
	var claimed *models.BackgroundJob

	err := ctxDB.Transaction(func(tx database.Database) error {
		var job models.BackgroundJob
		q := tx.Model(&models.BackgroundJob{}).
			Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ?", models.JobStatusQueued)
		if strings.TrimSpace(specificID) != "" {
			q = q.Where("id = ?", strings.TrimSpace(specificID))
		}
		if err := q.Order("created_at ASC").Limit(1).First(&job).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		if job.ID == "" {
			return nil
		}

		now := time.Now().UTC()
		nextAttempts := job.Attempts + 1
		res := tx.Model(&models.BackgroundJob{}).
			Where("id = ? AND status = ?", job.ID, models.JobStatusQueued).
			Updates(map[string]any{
				"status":     models.JobStatusRunning,
				"attempts":   nextAttempts,
				"progress":   int16(5),
				"started_at": now,
				"updated_at": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return nil
		}
		job.Status = models.JobStatusRunning
		job.Attempts = nextAttempts
		job.Progress = 5
		job.StartedAt = &now
		job.UpdatedAt = now
		claimed = &job
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

// ProcessNextJob claims and runs the oldest queued background job.
// Safe to invoke synchronously in tests.
func (w *BackgroundJobWorker) ProcessNextJob(ctx context.Context) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	job, err := w.claimJob(ctx, "")
	if err != nil || job == nil {
		return false, err
	}
	return true, w.executeClaimedJob(ctx, job)
}

// ProcessJobByID claims and runs a specific queued job by ID.
// Safe to invoke synchronously in tests.
func (w *BackgroundJobWorker) ProcessJobByID(ctx context.Context, jobID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	job, err := w.claimJob(ctx, jobID)
	if err != nil {
		return err
	}
	if job == nil {
		return gorm.ErrRecordNotFound
	}
	return w.executeClaimedJob(ctx, job)
}

func (w *BackgroundJobWorker) updateJobProgress(ctx context.Context, jobID string, progress int16) {
	if progress < 0 {
		progress = 0
	}
	if progress > 99 {
		progress = 99
	}
	ctxDB := database.WithContext(w.DB, ctx)
	_ = ctxDB.Model(&models.BackgroundJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"progress":   progress,
			"updated_at": time.Now().UTC(),
		}).Error
}

func (w *BackgroundJobWorker) markJobFailed(ctx context.Context, jobID, errMsg string) {
	now := time.Now().UTC()
	ctxDB := database.WithContext(w.DB, ctx)
	_ = ctxDB.Model(&models.BackgroundJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"status":        models.JobStatusFailed,
			"error_message": strings.TrimSpace(errMsg),
			"finished_at":   now,
			"updated_at":    now,
		}).Error
}

func (w *BackgroundJobWorker) markJobCompleted(ctx context.Context, jobID, mediaID string, meta map[string]any) error {
	now := time.Now().UTC()
	exp := now.Add(bgJobArtifactRetention)
	var metaPtr *string
	if meta != nil {
		if raw, err := json.Marshal(meta); err == nil {
			s := string(raw)
			metaPtr = &s
		}
	}
	ctxDB := database.WithContext(w.DB, ctx)
	return ctxDB.Model(&models.BackgroundJob{}).
		Where("id = ?", jobID).
		Updates(map[string]any{
			"status":           models.JobStatusCompleted,
			"progress":         int16(100),
			"result_media_id":  mediaID,
			"result_meta_json": metaPtr,
			"error_message":    "",
			"finished_at":      now,
			"expires_at":       exp,
			"updated_at":       now,
		}).Error
}

func (w *BackgroundJobWorker) executeClaimedJob(ctx context.Context, job *models.BackgroundJob) error {
	var execErr error
	switch job.JobType {
	case models.JobTypeReportZipExport:
		execErr = w.executeReportZipExport(ctx, job)
	case models.JobTypeLegerExcelExport:
		execErr = w.executeLegerExcelExport(ctx, job)
	default:
		execErr = fmt.Errorf("unsupported job_type %q", job.JobType)
	}
	if execErr != nil {
		w.markJobFailed(ctx, job.ID, execErr.Error())
		return execErr
	}
	return nil
}

var nonSafeFilenameRe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func safeArchivePart(raw, fallback string) string {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.ReplaceAll(cleaned, "/", "-")
	cleaned = strings.ReplaceAll(cleaned, "\\", "-")
	cleaned = nonSafeFilenameRe.ReplaceAllString(cleaned, "_")
	cleaned = strings.Trim(cleaned, "._-")
	if cleaned == "" {
		return fallback
	}
	if len(cleaned) > 64 {
		cleaned = cleaned[:64]
	}
	return cleaned
}

func hashTempFile(f *os.File) (string, int64, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func (w *BackgroundJobWorker) persistExportArtifact(
	ctx context.Context,
	job *models.BackgroundJob,
	scope string,
	ext string,
	mimeType string,
	originalName string,
	tmpFile *os.File,
) (*models.MediaObject, error) {
	drv, driverName, err := w.storageDriver()
	if err != nil {
		return nil, fmt.Errorf("object storage unavailable: %w", err)
	}

	hashHex, sizeBytes, err := hashTempFile(tmpFile)
	if err != nil {
		return nil, fmt.Errorf("failed to hash export artifact: %w", err)
	}

	mediaID := uuid.NewString()
	objectKey := fmt.Sprintf("%s/%s/%s%s", strings.TrimSpace(job.SchoolID), scope, mediaID, ext)
	if err := drv.Put(ctx, objectKey, tmpFile, sizeBytes, mimeType); err != nil {
		return nil, fmt.Errorf("failed to write export artifact to storage: %w", err)
	}

	jobIDCopy := job.ID
	var uploaderPtr *string
	if isValidUUID(job.CreatedByUserID) {
		uid := job.CreatedByUserID
		uploaderPtr = &uid
	}

	obj := &models.MediaObject{
		UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: mediaID},
		SchoolID:        strings.TrimSpace(job.SchoolID),
		UploaderUserID:  uploaderPtr,
		Scope:           scope,
		OwnerEntityType: "background_job",
		OwnerEntityID:   &jobIDCopy,
		StorageDriver:   driverName,
		ObjectKey:       objectKey,
		OriginalName:    sanitizeOriginalFilename(originalName),
		MimeType:        mimeType,
		SizeBytes:       sizeBytes,
		SHA256:          hashHex,
	}

	ctxDB := database.WithContext(w.DB, ctx)
	if err := ctxDB.Create(obj).Error; err != nil {
		_ = drv.Delete(context.WithoutCancel(ctx), objectKey)
		return nil, fmt.Errorf("failed to persist export media metadata: %w", err)
	}
	return obj, nil
}

func collectScopedFinalizedReportCards(
	db database.Database,
	schoolID string,
	payload ReportZipExportPayload,
) ([]models.ReportCard, map[string]models.Student, map[string]string, error) {
	var rcs []models.ReportCard
	if err := db.Model(&models.ReportCard{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, payload.AcademicYear, payload.Semester, models.ReportCardFinalized).
		Find(&rcs).Error; err != nil {
		return nil, nil, nil, err
	}
	if len(rcs) == 0 {
		return nil, map[string]models.Student{}, map[string]string{}, nil
	}

	// Build active enrollment class lookup for the target term
	var enrollments []models.StudentEnrollment
	enrQ := db.Model(&models.StudentEnrollment{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND is_active = ?",
			schoolID, payload.AcademicYear, payload.Semester, true)
	if payload.Scope == "class" && strings.TrimSpace(payload.ClassID) != "" {
		enrQ = enrQ.Where("class_id = ?", strings.TrimSpace(payload.ClassID))
	}
	_ = enrQ.Find(&enrollments).Error

	studentClassID := make(map[string]string, len(enrollments))
	allowedClassStudents := make(map[string]bool, len(enrollments))
	for _, e := range enrollments {
		studentClassID[e.StudentID] = e.ClassID
		if payload.Scope == "class" && strings.TrimSpace(e.ClassID) == strings.TrimSpace(payload.ClassID) {
			allowedClassStudents[e.StudentID] = true
		}
	}

	var students []models.Student
	_ = db.Model(&models.Student{}).Where("school_id = ?", schoolID).Find(&students).Error
	studentByID := make(map[string]models.Student, len(students))
	for _, st := range students {
		studentByID[st.ID] = st
		if studentClassID[st.ID] == "" && st.ClassID != nil && strings.TrimSpace(*st.ClassID) != "" {
			studentClassID[st.ID] = strings.TrimSpace(*st.ClassID)
		}
		if payload.Scope == "class" && len(enrollments) == 0 && st.ClassID != nil && strings.TrimSpace(*st.ClassID) == strings.TrimSpace(payload.ClassID) {
			allowedClassStudents[st.ID] = true
		}
	}

	var classes []models.Class
	_ = db.Model(&models.Class{}).Where("school_id = ?", schoolID).Find(&classes).Error
	classNameByID := make(map[string]string, len(classes))
	for _, cls := range classes {
		classNameByID[cls.ID] = cls.Name
	}

	filtered := make([]models.ReportCard, 0, len(rcs))
	studentClassName := make(map[string]string, len(rcs))
	for _, rc := range rcs {
		if payload.Scope == "class" && !allowedClassStudents[rc.StudentID] {
			continue
		}
		filtered = append(filtered, rc)
		cid := studentClassID[rc.StudentID]
		if cname := strings.TrimSpace(classNameByID[cid]); cname != "" {
			studentClassName[rc.StudentID] = cname
		} else {
			studentClassName[rc.StudentID] = "Kelas"
		}
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		ci := strings.ToLower(studentClassName[filtered[i].StudentID])
		cj := strings.ToLower(studentClassName[filtered[j].StudentID])
		if ci != cj {
			return ci < cj
		}
		ni := strings.ToLower(studentDisplayName(studentByID[filtered[i].StudentID]))
		nj := strings.ToLower(studentDisplayName(studentByID[filtered[j].StudentID]))
		if ni != nj {
			return ni < nj
		}
		return filtered[i].StudentID < filtered[j].StudentID
	})

	return filtered, studentByID, studentClassName, nil
}

func (w *BackgroundJobWorker) executeReportZipExport(ctx context.Context, job *models.BackgroundJob) error {
	var payload ReportZipExportPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return fmt.Errorf("invalid report_zip_export payload: %w", err)
	}
	paper, err := parseReportPaperSize(payload.Paper)
	if err != nil {
		return err
	}

	ctxDB := database.WithContext(w.DB, ctx)
	rcs, studentByID, studentClassName, err := collectScopedFinalizedReportCards(ctxDB, job.SchoolID, payload)
	if err != nil {
		return fmt.Errorf("failed to load finalized report cards: %w", err)
	}
	if len(rcs) == 0 {
		return errors.New("no finalized report cards found for export scope")
	}

	tmpFile, err := os.CreateTemp("", "aksara-rapor-export-*.zip")
	if err != nil {
		return fmt.Errorf("failed to create temporary zip file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	zw := zip.NewWriter(tmpFile)
	legacyRepo := &reportRepository{DB: ctxDB}
	usedEntryNames := make(map[string]bool, len(rcs))

	for idx, rc := range rcs {
		if ctx.Err() != nil {
			_ = zw.Close()
			return ctx.Err()
		}

		// Strict Snapshot Immutability & Cryptographic Integrity Verification
		if len(rc.Snapshot) == 0 {
			_ = zw.Close()
			return fmt.Errorf("snapshot integrity failed: empty snapshot for student %s", rc.StudentID)
		}
		computedHash := fmt.Sprintf("%x", sha256.Sum256(rc.Snapshot))
		if strings.TrimSpace(rc.SnapshotHash) == "" || !strings.EqualFold(computedHash, strings.TrimSpace(rc.SnapshotHash)) {
			_ = zw.Close()
			return fmt.Errorf("snapshot integrity verification failed (SHA-256 mismatch) for student %s", rc.StudentID)
		}

		pdf := newReportFpdf(paper)
		studentName := studentDisplayName(studentByID[rc.StudentID])
		nis := strings.TrimSpace(studentByID[rc.StudentID].NIS)
		className := studentClassName[rc.StudentID]

		if rc.SnapshotVersion == 2 {
			var snap KurmerReportSnapshotV2
			if uErr := json.Unmarshal(rc.Snapshot, &snap); uErr != nil {
				_ = zw.Close()
				return fmt.Errorf("corrupted v2 snapshot for student %s: %w", rc.StudentID, uErr)
			}
			if strings.TrimSpace(snap.Student.Name) != "" {
				studentName = snap.Student.Name
			}
			if strings.TrimSpace(snap.Student.NIS) != "" {
				nis = snap.Student.NIS
			}
			if strings.TrimSpace(snap.Student.ClassName) != "" && snap.Student.ClassName != "-" {
				className = snap.Student.ClassName
			}
			renderKurmerV2PDF(pdf, snap, paper)
		} else {
			var view reportView
			if uErr := json.Unmarshal(rc.Snapshot, &view); uErr != nil {
				_ = zw.Close()
				return fmt.Errorf("corrupted v1 snapshot for student %s: %w", rc.StudentID, uErr)
			}
			if strings.TrimSpace(view.StudentName) != "" {
				studentName = view.StudentName
			}
			if strings.TrimSpace(view.ClassName) != "" {
				className = view.ClassName
			}
			legacyRepo.renderStudentReportPDF(pdf, view)
		}

		var pdfBuf bytes.Buffer
		if err := pdf.Output(&pdfBuf); err != nil {
			_ = zw.Close()
			return fmt.Errorf("failed to render PDF for student %s: %w", rc.StudentID, err)
		}

		shortID := rc.StudentID
		if len(shortID) > 8 {
			shortID = shortID[:8]
		}
		nisPart := safeArchivePart(nis, "siswa")
		namePart := safeArchivePart(studentName, "peserta_didik")
		classDir := safeArchivePart(className, "kelas")
		entryName := fmt.Sprintf("%s/%s_%s_%s.pdf", classDir, nisPart, namePart, shortID)
		for suffix := 2; usedEntryNames[entryName]; suffix++ {
			entryName = fmt.Sprintf("%s/%s_%s_%s_%d.pdf", classDir, nisPart, namePart, shortID, suffix)
		}
		usedEntryNames[entryName] = true

		ew, err := zw.Create(entryName)
		if err != nil {
			_ = zw.Close()
			return fmt.Errorf("failed to add zip entry %s: %w", entryName, err)
		}
		if _, err := ew.Write(pdfBuf.Bytes()); err != nil {
			_ = zw.Close()
			return fmt.Errorf("failed to write zip entry %s: %w", entryName, err)
		}

		progress := int16(10 + ((idx + 1) * 80 / len(rcs)))
		w.updateJobProgress(ctx, job.ID, progress)
	}

	if err := zw.Close(); err != nil {
		return fmt.Errorf("failed to finalize zip archive: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("failed to sync temp zip file: %w", err)
	}

	scopeTag := "sekolah"
	if payload.Scope == "class" {
		scopeTag = "kelas_" + safeArchivePart(payload.ClassID, "rombel")
	}
	fileName := fmt.Sprintf("rapor_%s_s%d_%s.zip", scopeTag, payload.Semester, safeArchivePart(payload.AcademicYear, "ta"))

	mediaObj, err := w.persistExportArtifact(ctx, job, models.MediaScopeReportExport, ".zip", "application/zip", fileName, tmpFile)
	if err != nil {
		return err
	}

	return w.markJobCompleted(ctx, job.ID, mediaObj.ID, map[string]any{
		"file_name":     mediaObj.OriginalName,
		"file_size":     mediaObj.SizeBytes,
		"sha256":        mediaObj.SHA256,
		"report_count":  len(rcs),
		"scope":         payload.Scope,
		"class_id":      payload.ClassID,
		"academic_year": payload.AcademicYear,
		"semester":      payload.Semester,
		"paper":         paper,
	})
}

func (w *BackgroundJobWorker) executeLegerExcelExport(ctx context.Context, job *models.BackgroundJob) error {
	var payload LegerExcelExportPayload
	if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
		return fmt.Errorf("invalid leger_excel_export payload: %w", err)
	}

	ctxDB := database.WithContext(w.DB, ctx)
	var school models.School
	if err := ctxDB.Where("id = ?", job.SchoolID).First(&school).Error(); err != nil {
		return fmt.Errorf("school not found: %w", err)
	}
	var cls models.Class
	if err := ctxDB.Where("id = ? AND school_id = ?", payload.ClassID, job.SchoolID).First(&cls).Error(); err != nil {
		return fmt.Errorf("class not found: %w", err)
	}

	homeroomName := "-"
	if cls.HomeroomTeacherID != nil && strings.TrimSpace(*cls.HomeroomTeacherID) != "" {
		var teacher models.User
		if err := ctxDB.Where("id = ? AND school_id = ?", strings.TrimSpace(*cls.HomeroomTeacherID), job.SchoolID).First(&teacher).Error(); err == nil {
			homeroomName = firstNonEmpty(strings.TrimSpace(teacher.NamaLengkap), strings.TrimSpace(teacher.Username), "-")
		}
	}

	subjects, _, err := resolveKurmerClassTermSubjects(ctxDB, job.SchoolID, cls.ID, payload.AcademicYear, payload.Semester)
	if err != nil {
		return fmt.Errorf("failed to resolve class subjects: %w", err)
	}
	w.updateJobProgress(ctx, job.ID, 25)

	var enrollments []models.StudentEnrollment
	if err := ctxDB.Model(&models.StudentEnrollment{}).
		Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ? AND is_active = ?",
			job.SchoolID, cls.ID, payload.AcademicYear, payload.Semester, true).
		Find(&enrollments).Error; err != nil {
		return fmt.Errorf("failed to load enrollments: %w", err)
	}

	studentIDSet := make(map[string]bool, len(enrollments))
	studentIDs := make([]string, 0, len(enrollments))
	for _, e := range enrollments {
		sid := strings.TrimSpace(e.StudentID)
		if sid != "" && !studentIDSet[sid] {
			studentIDSet[sid] = true
			studentIDs = append(studentIDs, sid)
		}
	}

	var students []models.Student
	if len(studentIDs) > 0 {
		if err := ctxDB.Model(&models.Student{}).
			Where("school_id = ? AND id IN ?", job.SchoolID, studentIDs).
			Find(&students).Error; err != nil {
			return fmt.Errorf("failed to load students: %w", err)
		}
	}
	sort.SliceStable(students, func(i, j int) bool {
		ni := strings.ToLower(studentDisplayName(students[i]))
		nj := strings.ToLower(studentDisplayName(students[j]))
		if ni != nj {
			return ni < nj
		}
		return students[i].ID < students[j].ID
	})
	w.updateJobProgress(ctx, job.ID, 45)

	scoreByStudentSubject := make(map[string]map[string]*float64, len(students))
	attByStudent := make(map[string]models.Attendance, len(students))
	promoByStudent := make(map[string]models.StudentPromotionDecision, len(students))

	if len(studentIDs) > 0 {
		var sfgs []models.SubjectFinalGrade
		_ = ctxDB.Model(&models.SubjectFinalGrade{}).
			Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
				job.SchoolID, payload.AcademicYear, payload.Semester, studentIDs).
			Find(&sfgs).Error
		for _, g := range sfgs {
			var scorePtr *float64
			if g.FinalScoreRounded != nil {
				v := float64(*g.FinalScoreRounded)
				scorePtr = &v
			} else if g.FinalScore != nil {
				v := *g.FinalScore
				scorePtr = &v
			}
			if scorePtr == nil {
				continue
			}
			m := scoreByStudentSubject[g.StudentID]
			if m == nil {
				m = make(map[string]*float64)
				scoreByStudentSubject[g.StudentID] = m
			}
			m[g.SubjectID] = scorePtr
		}

		var atts []models.Attendance
		_ = ctxDB.Model(&models.Attendance{}).
			Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
				job.SchoolID, payload.AcademicYear, payload.Semester, studentIDs).
			Find(&atts).Error
		for _, a := range atts {
			attByStudent[a.StudentID] = a
		}

		if payload.Semester == 2 {
			var promos []models.StudentPromotionDecision
			_ = ctxDB.Model(&models.StudentPromotionDecision{}).
				Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
					job.SchoolID, payload.AcademicYear, payload.Semester, studentIDs).
				Find(&promos).Error
			for _, p := range promos {
				promoByStudent[p.StudentID] = p
			}
		}
	}
	w.updateJobProgress(ctx, job.ID, 70)

	legerSubjects := make([]jobs.LegerSubject, 0, len(subjects))
	for _, s := range subjects {
		legerSubjects = append(legerSubjects, jobs.LegerSubject{
			ID:    s.ID,
			Code:  s.Code,
			Title: s.Title,
		})
	}

	legerRows := make([]jobs.LegerStudentRow, 0, len(students))
	for idx, st := range students {
		att := attByStudent[st.ID]
		promoLabel := ""
		if p, ok := promoByStudent[st.ID]; ok {
			promoLabel = models.PromotionDecisionLabel(p.Decision, p.TargetGradeLevel)
		}
		legerRows = append(legerRows, jobs.LegerStudentRow{
			No:                idx + 1,
			StudentID:         st.ID,
			NIS:               strings.TrimSpace(st.NIS),
			NISN:              strings.TrimSpace(st.NISN),
			StudentName:       studentDisplayName(st),
			SubjectScores:     scoreByStudentSubject[st.ID],
			SickDays:          att.SickDays,
			PermissionDays:    att.PermissionDays,
			AbsentDays:        att.AbsentDays,
			PromotionDecision: promoLabel,
		})
	}

	gradeLevel := 0
	if cls.GradeLevel != nil {
		gradeLevel = int(*cls.GradeLevel)
	}
	fase := ""
	if cls.Fase != nil {
		fase = strings.TrimSpace(*cls.Fase)
	}

	tmpFile, err := os.CreateTemp("", "aksara-leger-*.xlsx")
	if err != nil {
		return fmt.Errorf("failed to create temporary xlsx file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	if err := jobs.WriteLegerXLSX(tmpFile, jobs.LegerWorkbookInput{
		SchoolName:      school.Name,
		SchoolNPSN:      school.NPSN,
		ClassName:       cls.Name,
		GradeLevel:      gradeLevel,
		Fase:            fase,
		AcademicYear:    payload.AcademicYear,
		Semester:        payload.Semester,
		HomeroomTeacher: homeroomName,
		Subjects:        legerSubjects,
		Rows:            legerRows,
	}); err != nil {
		return fmt.Errorf("failed to generate leger xlsx: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("failed to sync temp xlsx file: %w", err)
	}
	w.updateJobProgress(ctx, job.ID, 90)

	fileName := fmt.Sprintf("leger_%s_s%d_%s.xlsx",
		safeArchivePart(cls.Name, "kelas"),
		payload.Semester,
		safeArchivePart(payload.AcademicYear, "ta"),
	)
	mediaObj, err := w.persistExportArtifact(
		ctx,
		job,
		models.MediaScopeLegerExport,
		".xlsx",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		fileName,
		tmpFile,
	)
	if err != nil {
		return err
	}

	return w.markJobCompleted(ctx, job.ID, mediaObj.ID, map[string]any{
		"file_name":     mediaObj.OriginalName,
		"file_size":     mediaObj.SizeBytes,
		"sha256":        mediaObj.SHA256,
		"class_id":      cls.ID,
		"class_name":    cls.Name,
		"student_count": len(legerRows),
		"subject_count": len(legerSubjects),
		"academic_year": payload.AcademicYear,
		"semester":      payload.Semester,
	})
}

// --- HTTP Handlers ---

type backgroundJobRepository struct {
	DB     database.Database
	Worker *BackgroundJobWorker
}

func NewBackgroundJobRepository(db database.Database, worker *BackgroundJobWorker) *backgroundJobRepository {
	return &backgroundJobRepository{DB: db, Worker: worker}
}

type enqueueReportZipRequest struct {
	SchoolID     *string `json:"school_id"`
	Scope        string  `json:"scope"`
	ClassID      string  `json:"class_id"`
	AcademicYear string  `json:"academic_year"`
	Semester     int     `json:"semester"`
	Paper        string  `json:"paper"`
}

// EnqueueReportZipExport serves POST /api/v1/jobs/reports/export-zip
func (r *backgroundJobRepository) EnqueueReportZipExport(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	var req enqueueReportZipRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, req.SchoolID)
	if !ok {
		return
	}

	academicYear := strings.TrimSpace(req.AcademicYear)
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}
	if req.Semester != 1 && req.Semester != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester must be 1 or 2"})
		return
	}
	paper, err := parseReportPaperSize(req.Paper)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	classID := strings.TrimSpace(req.ClassID)
	if scope == "" {
		if classID != "" {
			scope = "class"
		} else {
			scope = "school"
		}
	}
	if scope != "class" && scope != "school" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scope must be 'class' or 'school'"})
		return
	}

	isOversight := auth.IsSchoolOversightRole(actor.Role)
	isHomeroomRole := actor.Role == auth.RoleWaliKelas || actor.Role == auth.LegacyRoleGuru
	if !isOversight && !isHomeroomRole {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	if scope == "school" {
		if !isOversight {
			c.JSON(http.StatusForbidden, gin.H{"error": "ekspor seluruh sekolah hanya diperbolehkan untuk admin atau kepala sekolah"})
			return
		}
		classID = ""
	} else {
		if !isValidUUID(classID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "valid class_id is required when scope is 'class'"})
			return
		}
		var cls models.Class
		if err := ctxDB.Where("id = ? AND school_id = ?", classID, *schoolID).First(&cls).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		if !isOversight {
			allowed, err := CanManageHomeroomClass(ctxDB, actor, classID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom permission"})
				return
			}
			if !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "wali kelas hanya dapat mengekspor rapor kelas binaannya sendiri"})
				return
			}
		}
	}

	payload := ReportZipExportPayload{
		Scope:        scope,
		ClassID:      classID,
		AcademicYear: academicYear,
		Semester:     req.Semester,
		Paper:        paper,
	}

	// Reject immediately with 422 if zero finalized report cards match scope/term.
	rcs, _, _, err := collectScopedFinalizedReportCards(ctxDB, *schoolID, payload)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify finalized report cards"})
		return
	}
	if len(rcs) == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "belum ada rapor terfinalisasi pada cakupan dan semester ini"})
		return
	}

	if !isValidUUID(actor.UserID) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing user identity"})
		return
	}

	payloadBytes, _ := json.Marshal(payload)
	job := models.BackgroundJob{
		SchoolID:        strings.TrimSpace(*schoolID),
		CreatedByUserID: actor.UserID,
		JobType:         models.JobTypeReportZipExport,
		Status:          models.JobStatusQueued,
		Progress:        0,
		PayloadJSON:     string(payloadBytes),
		MaxAttempts:     2,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		var activeCount int64
		if err := tx.Model(&models.BackgroundJob{}).
			Where("school_id = ? AND status IN ?", job.SchoolID, []string{models.JobStatusQueued, models.JobStatusRunning}).
			Count(&activeCount).Error; err != nil {
			return err
		}
		if activeCount >= bgJobMaxActivePerSchool {
			return errTooManyActiveExportJobs
		}
		if err := tx.Create(&job).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "background_job_enqueued",
			EntityType:   "background_job",
			EntityID:     job.ID,
			Semester:     req.Semester,
			AcademicYear: academicYear,
			AfterJSON:    auditJSON(map[string]any{"job_type": job.JobType, "scope": scope, "class_id": classID, "report_count": len(rcs)}),
		})
	}); err != nil {
		if errors.Is(err, errTooManyActiveExportJobs) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "terlalu banyak proses ekspor aktif untuk sekolah ini; tunggu hingga selesai"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue report zip export job"})
		return
	}

	if r.Worker != nil {
		r.Worker.EnqueueNotify(c.Request.Context(), job.ID)
	}

	c.JSON(http.StatusAccepted, gin.H{"data": toBackgroundJobResponse(job)})
}

type enqueueLegerExcelRequest struct {
	SchoolID     *string `json:"school_id"`
	ClassID      string  `json:"class_id"`
	AcademicYear string  `json:"academic_year"`
	Semester     int     `json:"semester"`
}

// EnqueueLegerExcelExport serves POST /api/v1/jobs/gradebook/export-leger
func (r *backgroundJobRepository) EnqueueLegerExcelExport(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	var req enqueueLegerExcelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, req.SchoolID)
	if !ok {
		return
	}

	classID := strings.TrimSpace(req.ClassID)
	if !isValidUUID(classID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid class_id is required"})
		return
	}
	academicYear := strings.TrimSpace(req.AcademicYear)
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}
	if req.Semester != 1 && req.Semester != 2 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester must be 1 or 2"})
		return
	}

	isOversight := auth.IsSchoolOversightRole(actor.Role)
	isHomeroomRole := actor.Role == auth.RoleWaliKelas || actor.Role == auth.LegacyRoleGuru
	if !isOversight && !isHomeroomRole {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	var cls models.Class
	if err := ctxDB.Where("id = ? AND school_id = ?", classID, *schoolID).First(&cls).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}
	if !isOversight {
		allowed, err := CanManageHomeroomClass(ctxDB, actor, classID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom permission"})
			return
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "wali kelas hanya dapat mengekspor leger nilai kelas binaannya sendiri"})
			return
		}
	}

	if !isValidUUID(actor.UserID) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing user identity"})
		return
	}

	payload := LegerExcelExportPayload{
		ClassID:      classID,
		AcademicYear: academicYear,
		Semester:     req.Semester,
	}
	payloadBytes, _ := json.Marshal(payload)

	job := models.BackgroundJob{
		SchoolID:        strings.TrimSpace(*schoolID),
		CreatedByUserID: actor.UserID,
		JobType:         models.JobTypeLegerExcelExport,
		Status:          models.JobStatusQueued,
		Progress:        0,
		PayloadJSON:     string(payloadBytes),
		MaxAttempts:     2,
	}

	if err := ctxDB.Transaction(func(tx database.Database) error {
		var activeCount int64
		if err := tx.Model(&models.BackgroundJob{}).
			Where("school_id = ? AND status IN ?", job.SchoolID, []string{models.JobStatusQueued, models.JobStatusRunning}).
			Count(&activeCount).Error; err != nil {
			return err
		}
		if activeCount >= bgJobMaxActivePerSchool {
			return errTooManyActiveExportJobs
		}
		if err := tx.Create(&job).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "background_job_enqueued",
			EntityType:   "background_job",
			EntityID:     job.ID,
			Semester:     req.Semester,
			AcademicYear: academicYear,
			AfterJSON:    auditJSON(map[string]any{"job_type": job.JobType, "class_id": classID}),
		})
	}); err != nil {
		if errors.Is(err, errTooManyActiveExportJobs) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "terlalu banyak proses ekspor aktif untuk sekolah ini; tunggu hingga selesai"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to enqueue leger excel export job"})
		return
	}

	if r.Worker != nil {
		r.Worker.EnqueueNotify(c.Request.Context(), job.ID)
	}

	c.JSON(http.StatusAccepted, gin.H{"data": toBackgroundJobResponse(job)})
}

// ListJobs serves GET /api/v1/jobs
func (r *backgroundJobRepository) ListJobs(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if !auth.IsSchoolOversightRole(actor.Role) && !auth.IsTeacherRole(actor.Role) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	q := ctxDB.Model(&models.BackgroundJob{})
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing school context"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	} else if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}

	// Non-oversight educators see strictly their own jobs.
	if !auth.IsSchoolOversightRole(actor.Role) {
		if actor.UserID == "" {
			c.JSON(http.StatusOK, gin.H{"data": []backgroundJobResponse{}, "meta": gin.H{"offset": offset, "limit": limit, "total": 0, "count": 0}})
			return
		}
		q = q.Where("created_by_user_id = ?", actor.UserID)
	}

	if jt := strings.TrimSpace(c.Query("job_type")); jt != "" {
		q = q.Where("job_type = ?", jt)
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		q = q.Where("status = ?", st)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count background jobs"})
		return
	}

	var rows []models.BackgroundJob
	if err := q.Offset(offset).Limit(limit).Order("created_at desc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load background jobs"})
		return
	}

	out := make([]backgroundJobResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, toBackgroundJobResponse(row))
	}
	c.JSON(http.StatusOK, gin.H{
		"data": out,
		"meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(out)},
	})
}

// GetJob serves GET /api/v1/jobs/:id
func (r *backgroundJobRepository) GetJob(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if !auth.IsSchoolOversightRole(actor.Role) && !auth.IsTeacherRole(actor.Role) {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}

	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}

	var job models.BackgroundJob
	q := ctxDB.Where("id = ?", id)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&job).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load background job"})
		return
	}

	// Anti-IDOR: non-oversight teachers may view ONLY jobs they created.
	if !auth.IsSchoolOversightRole(actor.Role) && strings.TrimSpace(job.CreatedByUserID) != actor.UserID {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": toBackgroundJobResponse(job)})
}
