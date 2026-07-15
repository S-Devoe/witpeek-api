package posts

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/helpers"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
)

const (
	// Cache key prefix for author posts
	AuthorPostsCachePrefix = "posts:author:"
	// Cache key prefix for single post
	SinglePostCachePrefix = "posts:single:"

	// Global cache key for the 24h map feed (same payload for every viewer).
	MapPostsCacheKey = "posts:map:v1"

	// Cache TTL
	AuthorPostsCacheTTL = 10 * time.Minute // Cache author posts for 10 minutes
	SinglePostCacheTTL  = 30 * time.Minute // Cache single post for 30 minutes
	MapPostsCacheTTL    = 60 * time.Second // Cache the global map feed for 60 seconds
)

// PostCacheInvalidator provides methods to invalidate post-related caches
// This is a standalone struct that can be used by any package (e.g., comments)
type PostCacheInvalidator struct {
	redisClient *redis.Client
}

// NewPostCacheInvalidator creates a new cache invalidator
func NewPostCacheInvalidator(redisClient *redis.Client) *PostCacheInvalidator {
	return &PostCacheInvalidator{
		redisClient: redisClient,
	}
}

// InvalidateAuthorPosts invalidates all cached posts for an author
// Call this when:
// - A new post is created
// - A post is updated/deleted
// - Comment count changes on any of the author's posts
// - Like count changes on any of the author's posts
func (p *PostCacheInvalidator) InvalidateAuthorPosts(ctx context.Context, authorID string) error {
	if p == nil || p.redisClient == nil {
		return nil
	}

	pattern := fmt.Sprintf("%s%s:viewer:*", AuthorPostsCachePrefix, authorID)
	return p.invalidateByPattern(ctx, pattern)
}

// InvalidateViewerCache invalidates all cached posts that a viewer has seen
// Call this when:
// - The viewer likes/unlikes any post
func (p *PostCacheInvalidator) InvalidateViewerCache(ctx context.Context, viewerID string) error {
	if p == nil || p.redisClient == nil {
		return nil
	}

	pattern := fmt.Sprintf("%s*:viewer:%s", AuthorPostsCachePrefix, viewerID)
	return p.invalidateByPattern(ctx, pattern)
}

// InvalidateSpecificCache invalidates cache for a specific author-viewer pair
func (p *PostCacheInvalidator) InvalidateSpecificCache(ctx context.Context, authorID, viewerID string) error {
	if p == nil || p.redisClient == nil {
		return nil
	}

	cacheKey := fmt.Sprintf("%s%s:viewer:%s", AuthorPostsCachePrefix, authorID, viewerID)
	return p.redisClient.Del(ctx, cacheKey).Err()
}

// InvalidateSinglePost invalidates all cached versions of a single post
// Call this when:
// - Post is updated/deleted
// - Comment count changes
// - Like count changes
// - View count changes
func (p *PostCacheInvalidator) InvalidateSinglePost(ctx context.Context, postID string) error {
	if p == nil || p.redisClient == nil {
		return nil
	}

	pattern := fmt.Sprintf("%s%s:viewer:*", SinglePostCachePrefix, postID)
	return p.invalidateByPattern(ctx, pattern)
}

// invalidateByPattern deletes all keys matching a pattern
func (p *PostCacheInvalidator) invalidateByPattern(ctx context.Context, pattern string) error {
	var cursor uint64

	for {
		keys, nextCursor, err := p.redisClient.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("failed to scan keys with pattern %s: %w", pattern, err)
		}

		if len(keys) > 0 {
			pipe := p.redisClient.Pipeline()
			for _, key := range keys {
				pipe.Del(ctx, key)
			}
			_, _ = pipe.Exec(ctx)
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nil
}

// buildAuthorPostsCacheKey generates a cache key for author posts
// The key includes authorId, viewerId, and limit since IsLiked status depends on the viewer
// and different limits may return different result sets
func buildAuthorPostsCacheKey(authorID, viewerID string, limit int32) string {
	return fmt.Sprintf("%s%s:viewer:%s:limit:%d", AuthorPostsCachePrefix, authorID, viewerID, limit)
}

// buildSinglePostCacheKey generates a cache key for a single post
// The key includes both postId and viewerId since IsLiked status depends on the viewer
func buildSinglePostCacheKey(postID, viewerID string) string {
	return fmt.Sprintf("%s%s:viewer:%s", SinglePostCachePrefix, postID, viewerID)
}

// getCachedAuthorPosts retrieves cached posts for an author
func (h *PostHandler) getCachedAuthorPosts(ctx context.Context, authorID, viewerID string, limit int32) ([]PostResponse, bool, error) {
	if h.Deps.RedisClient == nil {
		return nil, false, nil
	}

	cacheKey := buildAuthorPostsCacheKey(authorID, viewerID, limit)
	cached, err := h.Deps.RedisClient.Client.Get(ctx, cacheKey).Result()
	if err == redis.Nil {
		return nil, false, nil // Cache miss
	}
	if err != nil {
		return nil, false, err
	}

	var posts []PostResponse
	if err := json.Unmarshal([]byte(cached), &posts); err != nil {
		return nil, false, err
	}

	return posts, true, nil
}

// cacheAuthorPosts stores author posts in cache
func (h *PostHandler) cacheAuthorPosts(ctx context.Context, authorID, viewerID string, limit int32, posts []PostResponse) error {
	if h.Deps.RedisClient == nil {
		return nil
	}

	cacheKey := buildAuthorPostsCacheKey(authorID, viewerID, limit)
	postsJSON, err := json.Marshal(posts)
	if err != nil {
		return err
	}

	return h.Deps.RedisClient.Client.SetEx(ctx, cacheKey, postsJSON, AuthorPostsCacheTTL).Err()
}

// InvalidateAuthorPostsCache invalidates all cached posts for an author
// Call this when a new post is created or an existing post is updated/deleted
func (h *PostHandler) InvalidateAuthorPostsCache(ctx context.Context, authorID string) error {
	if h.PostCacheInvalidator == nil {
		return nil
	}
	return h.PostCacheInvalidator.InvalidateAuthorPosts(ctx, authorID)
}

// InvalidateViewerPostsCache invalidates all cached posts that a viewer has seen
// Call this when a user likes/unlikes any post (since IsLiked status changes)
func (h *PostHandler) InvalidateViewerPostsCache(ctx context.Context, viewerID string) error {
	if h.PostCacheInvalidator == nil {
		return nil
	}
	return h.PostCacheInvalidator.InvalidateViewerCache(ctx, viewerID)
}

// ==================== Single Post Cache Methods ====================

// getCachedSinglePost retrieves a cached single post
func (h *PostHandler) getCachedSinglePost(ctx context.Context, postID, viewerID string) (*PostResponse, bool, error) {
	if h.Deps.RedisClient == nil {
		return nil, false, nil
	}

	cacheKey := buildSinglePostCacheKey(postID, viewerID)
	cached, err := h.Deps.RedisClient.Client.Get(ctx, cacheKey).Result()
	if err == redis.Nil {
		return nil, false, nil // Cache miss
	}
	if err != nil {
		return nil, false, err
	}

	var post PostResponse
	if err := json.Unmarshal([]byte(cached), &post); err != nil {
		return nil, false, err
	}

	return &post, true, nil
}

// cacheSinglePost stores a single post in cache
func (h *PostHandler) cacheSinglePost(ctx context.Context, postID, viewerID string, post *PostResponse) error {
	if h.Deps.RedisClient == nil {
		return nil
	}

	cacheKey := buildSinglePostCacheKey(postID, viewerID)
	postJSON, err := json.Marshal(post)
	if err != nil {
		return err
	}

	return h.Deps.RedisClient.Client.SetEx(ctx, cacheKey, postJSON, SinglePostCacheTTL).Err()
}

// InvalidateSinglePostCache invalidates all cached versions of a single post
// Call this when post is updated/deleted or counts change
func (h *PostHandler) InvalidateSinglePostCache(ctx context.Context, postID string) error {
	if h.PostCacheInvalidator == nil {
		return nil
	}
	return h.PostCacheInvalidator.InvalidateSinglePost(ctx, postID)
}

// overlayRedisLikeCounts overlays real-time like counts from Redis onto a slice of PostResponse.
// Redis is the authoritative source for like counts; the DB value (which may lag due to async
// workers or cached data) is only used as a fallback when the Redis key does not exist.
//
// It fetches all likes set cardinalities in a single pipeline to minimise round-trips.
func (h *PostHandler) overlayRedisLikeCounts(ctx context.Context, posts []PostResponse) {
	if h.Deps.RedisClient == nil || len(posts) == 0 {
		return
	}

	pipe := h.Deps.RedisClient.Client.Pipeline()
	scardCmds := make([]*redis.IntCmd, len(posts))
	existsCmds := make([]*redis.IntCmd, len(posts))
	for i, p := range posts {
		key := redisx.PostLikeKey(p.ID)
		scardCmds[i] = pipe.SCard(ctx, key)
		existsCmds[i] = pipe.Exists(ctx, key)
	}
	_, err := pipe.Exec(ctx)
	if err != nil && err != redis.Nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "overlay_redis_like_counts_pipeline",
			"message": "failed to fetch like counts from Redis; using DB counts",
		})
		return
	}

	for i := range posts {
		if scardCmds[i].Err() == nil {
			count := scardCmds[i].Val()
			if count > 0 {
				posts[i].LikesCount = int32(count)
			} else if count == 0 && existsCmds[i].Err() == nil && existsCmds[i].Val() == 1 {
				// Key exists with 0 members — all likes were removed; Redis is authoritative.
				posts[i].LikesCount = 0
			}
			// Key does not exist → keep the DB value as fallback.
		}
	}
}

// overlayRedisLikeCountSingle overlays the real-time like count from Redis onto a single PostResponse.
func (h *PostHandler) overlayRedisLikeCountSingle(ctx context.Context, post *PostResponse) {
	if h.Deps.RedisClient == nil || post == nil {
		return
	}

	likesKey := redisx.PostLikeKey(post.ID)

	// Check if the key exists first; SCARD returns 0 for missing keys.
	exists, err := h.Deps.RedisClient.Client.Exists(ctx, likesKey).Result()
	if err != nil || exists == 0 {
		// Key missing → keep the DB value as fallback.
		return
	}

	count, err := h.Deps.RedisClient.Client.SCard(ctx, likesKey).Result()
	if err != nil {
		return
	}
	post.LikesCount = int32(count)
}

// refreshPostCounts fetches the latest likes_count, comments_count, views_count
// and is_liked from the database + Redis and applies them to a (possibly cached)
// PostResponse.  This is the primary mechanism that keeps the GetPostByID
// response consistent with GetAllPosts — the DB is the source of truth for
// comments and views, while the Redis likes SET is the source of truth for
// likes.
func (h *PostHandler) refreshPostCounts(ctx context.Context, post *PostResponse, viewerID string) {
	if post == nil {
		return
	}

	// 1. Fetch the latest counts from the database (cheap single-row PK lookup).
	counts, err := h.Deps.Store.GetPostCounts(ctx, db.GetPostCountsParams{
		ID:            post.ID,
		CurrentUserID: helpers.StringToPGText(viewerID),
	})
	if err != nil {
		h.Deps.Logger.PrintError(err, map[string]string{
			"action":  "refresh_post_counts_db",
			"post_id": post.ID,
			"error":   err.Error(),
		})
		// Fall through — we'll still try Redis for likes
	} else {
		post.CommentsCount = counts.CommentsCount
		post.ViewsCount = counts.ViewsCount
		post.LikesCount = counts.LikesCount // DB baseline
		post.IsLiked = counts.IsLiked
	}

	// 2. Overlay the Redis likes SET cardinality (source of truth for likes).
	h.overlayRedisLikeCountSingle(ctx, post)
}
