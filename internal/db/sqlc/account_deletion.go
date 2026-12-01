package db

import (
	"context"
	"fmt"
)

// SoftDeleteUserResult reports what a soft delete touched outside the
// database, so the caller can clean up caches (Redis live status etc.).
type SoftDeleteUserResult struct {
	EndedStreamIDs []string
	DeletedPostIDs []string
}

// HardDeleteUserResult lists the rows whose like sets in Redis still contain
// the deleted user, so the caller can remove them.
type HardDeleteUserResult struct {
	Deleted         bool
	LikedPostIDs    []string
	LikedCommentIDs []string
}

// SoftDeleteUserTx deletes an account the way a user expects "delete my
// account" to behave, while keeping the user row for the retention period:
//   - the account is marked deleted (it can no longer sign in, and its email,
//     phone number and username are free to register again);
//   - follow and trusted-contact links are removed in both directions, so the
//     user stops receiving and triggering alerts/notifications;
//   - their posts and comments are hidden and comment counts are corrected;
//   - any running alert/livestream is ended and active incident responses are
//     cancelled; registered devices and pending OTPs are removed.
//
// It returns ErrRecordNotFound if the account does not exist or is already deleted.
func (store *SQLStore) SoftDeleteUserTx(ctx context.Context, userID string) (SoftDeleteUserResult, error) {
	var result SoftDeleteUserResult

	err := store.ExecTx(ctx, func(q *Queries) error {
		affected, err := q.SoftDeleteUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("soft delete user: %w", err)
		}
		if affected == 0 {
			return ErrRecordNotFound
		}

		if err := q.DeleteUserFollows(ctx, userID); err != nil {
			return fmt.Errorf("delete follows: %w", err)
		}

		owners, err := q.DeleteUserTrustedContacts(ctx, userID)
		if err != nil {
			return fmt.Errorf("delete trusted contacts: %w", err)
		}
		if owners = uniqueStrings(owners, userID); len(owners) > 0 {
			if err := q.RecalculateTrustedContactCounts(ctx, owners); err != nil {
				return fmt.Errorf("recalculate trusted contact counts: %w", err)
			}
		}

		result.DeletedPostIDs, err = q.SoftDeleteUserPosts(ctx, userID)
		if err != nil {
			return fmt.Errorf("soft delete posts: %w", err)
		}

		postIDs, err := q.SoftDeleteUserComments(ctx, userID)
		if err != nil {
			return fmt.Errorf("soft delete comments: %w", err)
		}
		if postIDs = uniqueStrings(postIDs, ""); len(postIDs) > 0 {
			if err := q.RecalculatePostCommentCounts(ctx, postIDs); err != nil {
				return fmt.Errorf("recalculate comment counts: %w", err)
			}
		}

		result.EndedStreamIDs, err = q.EndUserLiveStreams(ctx, userID)
		if err != nil {
			return fmt.Errorf("end live streams: %w", err)
		}

		if err := q.CancelUserActiveIncidentResponses(ctx, userID); err != nil {
			return fmt.Errorf("cancel incident responses: %w", err)
		}
		if err := q.DeleteUserDevices(ctx, userID); err != nil {
			return fmt.Errorf("delete devices: %w", err)
		}
		if err := q.DeleteTokenByUserId(ctx, userID); err != nil {
			return fmt.Errorf("delete otp tokens: %w", err)
		}
		return nil
	})

	return result, err
}

// HardDeleteUserTx permanently removes a soft-deleted account. All foreign
// keys to users cascade (chats.created_by is set to NULL), so the remaining
// rows that reference the user (likes, messages, chat memberships, medical
// info, alert settings, hidden posts and comments, ...) are removed with it.
// Denormalised counters on other users' posts and comments are recalculated
// in the same transaction so nothing is left pointing at the deleted user.
// Accounts that are not soft-deleted are never touched.
func (store *SQLStore) HardDeleteUserTx(ctx context.Context, userID string) (HardDeleteUserResult, error) {
	var result HardDeleteUserResult

	err := store.ExecTx(ctx, func(q *Queries) error {
		likedPosts, err := q.GetPostIDsLikedByUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("get liked posts: %w", err)
		}
		likedComments, err := q.GetCommentIDsLikedByUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("get liked comments: %w", err)
		}
		// Replies by other users to this user's comments cascade away with
		// them, so those posts' comment counts need recalculating too.
		commentedPosts, err := q.GetPostIDsCommentedByUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("get commented posts: %w", err)
		}

		affected, err := q.HardDeleteUser(ctx, userID)
		if err != nil {
			return fmt.Errorf("hard delete user: %w", err)
		}
		if affected == 0 {
			return nil // not soft-deleted (or already gone): nothing to do
		}
		result.Deleted = true

		// Rows of posts/comments that were themselves deleted by the cascade
		// simply don't match the UPDATEs below.
		if len(likedPosts) > 0 {
			if err := q.RecalculatePostLikeCounts(ctx, likedPosts); err != nil {
				return fmt.Errorf("recalculate post like counts: %w", err)
			}
		}
		if len(likedComments) > 0 {
			if err := q.RecalculateCommentLikeCounts(ctx, likedComments); err != nil {
				return fmt.Errorf("recalculate comment like counts: %w", err)
			}
		}
		if len(commentedPosts) > 0 {
			if err := q.RecalculatePostCommentCounts(ctx, commentedPosts); err != nil {
				return fmt.Errorf("recalculate comment counts: %w", err)
			}
		}

		result.LikedPostIDs = likedPosts
		result.LikedCommentIDs = likedComments
		return nil
	})

	return result, err
}

// uniqueStrings de-duplicates ids and drops empty values and skip.
func uniqueStrings(ids []string, skip string) []string {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" || id == skip {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
