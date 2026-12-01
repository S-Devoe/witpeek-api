package workers

import (
	"context"
	"strconv"
	"time"

	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
)

const (
	// AccountRetentionPeriod is how long a soft-deleted account is kept before
	// it is permanently deleted.
	AccountRetentionPeriod = 2 * 365 * 24 * time.Hour

	accountPurgeInterval  = 24 * time.Hour
	accountPurgeBatchSize = 100
	// accountPurgeMaxBatches bounds one run; anything left is picked up next run.
	accountPurgeMaxBatches = 50
)

// AccountDeletionScheduler permanently deletes accounts whose soft delete is
// older than AccountRetentionPeriod. It runs once at startup and then daily.
// Running it on several instances at once is safe: each hard delete is a
// guarded, idempotent transaction.
type AccountDeletionScheduler struct {
	deps     *deps.Dependencies
	ticker   *time.Ticker
	stopChan chan struct{}
	now      func() time.Time
}

func NewAccountDeletionScheduler(d *deps.Dependencies) *AccountDeletionScheduler {
	return &AccountDeletionScheduler{
		deps:     d,
		stopChan: make(chan struct{}),
		now:      time.Now,
	}
}

func (s *AccountDeletionScheduler) Start() {
	s.ticker = time.NewTicker(accountPurgeInterval)
	go func() {
		s.PurgeExpiredAccounts(context.Background())
		for {
			select {
			case <-s.ticker.C:
				s.PurgeExpiredAccounts(context.Background())
			case <-s.stopChan:
				return
			}
		}
	}()
	s.deps.Logger.PrintInfo("Account deletion scheduler started", map[string]string{
		"interval":  accountPurgeInterval.String(),
		"retention": AccountRetentionPeriod.String(),
	})
}

func (s *AccountDeletionScheduler) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
	close(s.stopChan)
}

// PurgeExpiredAccounts hard-deletes accounts past the retention period and
// returns how many were removed.
func (s *AccountDeletionScheduler) PurgeExpiredAccounts(ctx context.Context) int {
	cutoff := s.now().Add(-AccountRetentionPeriod)
	purged := 0

	for range accountPurgeMaxBatches {
		listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		ids, err := s.deps.Store.GetUsersDueForHardDelete(listCtx, db.GetUsersDueForHardDeleteParams{
			Limit:         accountPurgeBatchSize,
			DeletedBefore: cutoff,
		})
		cancel()
		if err != nil {
			s.deps.Logger.PrintError(err, map[string]string{"action": "list_accounts_for_hard_delete"})
			return purged
		}
		if len(ids) == 0 {
			break
		}

		failed := 0
		for _, id := range ids {
			if s.hardDelete(ctx, id) {
				purged++
			} else {
				failed++
			}
		}
		// If nothing in the batch could be deleted, the next query would return
		// the same rows; stop and retry on the next run.
		if failed == len(ids) {
			break
		}
	}

	if purged > 0 {
		s.deps.Logger.PrintInfo("Hard-deleted expired accounts", map[string]string{
			"count": strconv.Itoa(purged),
		})
	}
	return purged
}

func (s *AccountDeletionScheduler) hardDelete(ctx context.Context, userID string) bool {
	txCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	result, err := s.deps.Store.HardDeleteUserTx(txCtx, userID)
	if err != nil {
		s.deps.Logger.PrintError(err, map[string]string{"action": "hard_delete_account", "user_id": userID})
		return false
	}
	if !result.Deleted {
		return false
	}

	// Redis like sets are the live source for like counts; drop the user from them.
	if s.deps.RedisClient != nil {
		rc := s.deps.RedisClient.Client
		pipe := rc.Pipeline()
		for _, postID := range result.LikedPostIDs {
			pipe.SRem(txCtx, redisx.PostLikeKey(postID), userID)
		}
		for _, commentID := range result.LikedCommentIDs {
			pipe.SRem(txCtx, redisx.CommentLikesKey(commentID), userID)
		}
		pipe.Del(txCtx, redisx.UserProfileKey(userID), redisx.AlertSettingsKey(userID))
		if _, err := pipe.Exec(txCtx); err != nil {
			s.deps.Logger.PrintError(err, map[string]string{"action": "hard_delete_redis_cleanup", "user_id": userID})
		}
	}
	return true
}
