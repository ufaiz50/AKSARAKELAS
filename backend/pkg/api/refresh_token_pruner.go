package api

import (
	"context"
	"os"
	"strings"
	"sync"
	"time"

	"golang-rest-api-template/pkg/database"

	"go.uber.org/zap"
)

const (
	RefreshTokenPruneBatchSize    = 1000
	RefreshTokenPruneRetention    = 7 * 24 * time.Hour
	RefreshTokenPruneInitialDelay = 60 * time.Second
	RefreshTokenPruneInterval     = 6 * time.Hour
)

// RefreshTokenPruneStore is an optional test hook implemented by fake databases
// to execute batch refresh token pruning without PostgreSQL.
type RefreshTokenPruneStore interface {
	PruneRefreshTokensBatch(ctx context.Context, cutoff time.Time, batchSize int) (int64, error)
}

// PruneIntervalFromEnv returns the refresh token pruning interval configured via
// REFRESH_TOKEN_PRUNE_INTERVAL, defaulting to 6h when unset or invalid.
func PruneIntervalFromEnv() time.Duration {
	raw := strings.TrimSpace(os.Getenv("REFRESH_TOKEN_PRUNE_INTERVAL"))
	if raw == "" {
		return RefreshTokenPruneInterval
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return RefreshTokenPruneInterval
	}
	return d
}

// PruneExpiredRefreshTokensOnce deletes stale revoked or expired refresh tokens
// in batches of up to batchSize rows. Rows with recent expires_at (within 7 days)
// and non-revoked status are preserved so active token family used_at history stays intact.
func PruneExpiredRefreshTokensOnce(ctx context.Context, db database.Database, now time.Time, batchSize int) (int64, error) {
	if db == nil {
		return 0, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if batchSize <= 0 {
		batchSize = RefreshTokenPruneBatchSize
	}

	cutoff := now.UTC().Add(-RefreshTokenPruneRetention)
	var totalDeleted int64

	if store, ok := db.(RefreshTokenPruneStore); ok {
		for {
			if ctx.Err() != nil {
				return totalDeleted, ctx.Err()
			}
			deleted, err := store.PruneRefreshTokensBatch(ctx, cutoff, batchSize)
			if err != nil {
				return totalDeleted, err
			}
			totalDeleted += deleted
			if deleted < int64(batchSize) {
				break
			}
		}
		return totalDeleted, nil
	}

	gdb, ok := db.(*database.GormDatabase)
	if !ok || gdb == nil || gdb.DB == nil {
		return 0, nil
	}

	for {
		if ctx.Err() != nil {
			return totalDeleted, ctx.Err()
		}
		res := gdb.DB.WithContext(ctx).Exec(
			`DELETE FROM refresh_tokens WHERE id IN (
				SELECT id FROM refresh_tokens
				WHERE (revoked_at IS NOT NULL AND revoked_at < ?) OR (expires_at < ?)
				LIMIT ?
			)`,
			cutoff, cutoff, batchSize,
		)
		if res.Error != nil {
			return totalDeleted, res.Error
		}
		totalDeleted += res.RowsAffected
		if res.RowsAffected < int64(batchSize) {
			break
		}
	}

	return totalDeleted, nil
}

// StartRefreshTokenPruner spawns the periodic background refresh token pruner
// that waits 60s after boot and then prunes every 6h (or REFRESH_TOKEN_PRUNE_INTERVAL).
// It stops cleanly when ctx is canceled and signals completion via wg.
func StartRefreshTokenPruner(ctx context.Context, db database.Database, logger *zap.Logger, wg *sync.WaitGroup) {
	startRefreshTokenPrunerWithTiming(ctx, db, logger, wg, RefreshTokenPruneInitialDelay, PruneIntervalFromEnv())
}

func startRefreshTokenPrunerWithTiming(
	ctx context.Context,
	db database.Database,
	logger *zap.Logger,
	wg *sync.WaitGroup,
	initialDelay time.Duration,
	interval time.Duration,
) {
	if ctx == nil {
		ctx = context.Background()
	}
	if interval <= 0 {
		interval = RefreshTokenPruneInterval
	}
	if wg != nil {
		wg.Add(1)
	}

	go func() {
		if wg != nil {
			defer wg.Done()
		}

		runPrune := func() {
			deleted, err := PruneExpiredRefreshTokensOnce(ctx, db, refreshNow().UTC(), RefreshTokenPruneBatchSize)
			if err != nil {
				if ctx.Err() == nil && logger != nil {
					logger.Warn("refresh token prune failed", zap.Error(err))
				}
				return
			}
			if deleted > 0 && logger != nil {
				logger.Info("pruned stale refresh tokens", zap.Int64("deleted_count", deleted))
			}
		}

		if initialDelay > 0 {
			timer := time.NewTimer(initialDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		} else if ctx.Err() != nil {
			return
		}

		runPrune()

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runPrune()
			}
		}
	}()
}
