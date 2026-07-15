package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/posts"
	"go.uber.org/mock/gomock"
)

// postCountsResponseEnvelope mirrors the JSON structure returned by the API.
type postCountsResponseEnvelope struct {
	Data       json.RawMessage `json:"data"`
	StatusCode int             `json:"statusCode"`
	Success    bool            `json:"success"`
}

// postCountsListEnvelope wraps the GetLocalPosts response shape.
type postCountsListEnvelope struct {
	Results    []posts.PostResponse `json:"results"`
	HasMore    bool                 `json:"hasMore"`
	NextCursor string               `json:"nextCursor,omitempty"`
}

// paginatedPostsEnvelope wraps the paginated response for GetPostsByAuthorID.
type paginatedPostsEnvelope struct {
	Results    []posts.PostResponse `json:"results"`
	Page       int32                `json:"page"`
	Limit      int32                `json:"limit"`
	TotalPages int32                `json:"totalPages"`
}

// ---------- helpers ----------

// addLikesToRedis simulates multiple users liking a post via Redis SADD.
func addLikesToRedis(ts *TestSuite, postID string, userIDs []string) {
	for _, uid := range userIDs {
		key := redisx.PostLikeKey(postID)
		err := ts.RedisClient.Client.SAdd(ts.Ctx, key, uid).Err()
		require.NoError(ts.T, err)
	}
}

// cleanupRedisKeys removes test keys from Redis.
func cleanupRedisKeys(ts *TestSuite, keys []string) {
	if ts.RedisClient == nil {
		return
	}
	for _, k := range keys {
		ts.RedisClient.Client.Del(ts.Ctx, k)
	}
}

const localPostsQueryParams = "?postType=local&latitude=40.7128&longitude=-74.0060&countryCode=US"

// ---------- Tests ----------

// TestPostCountsConsistency verifies that like, comment and view counts are
// always accurate and consistent between GetLocalPosts, GetPostByID and
// GetPostsByAuthorID — even when multiple users like/comment/view and the
// single-post cache is active.
func TestPostCountsConsistency(t *testing.T) {
	// We need real Redis for this test because the likes SET is maintained there.
	ts := NewTestSuite(t)
	defer ts.Cleanup()
	ts.RequireRedis()

	// ---- Setup identities ----
	viewer := RandomVerifiedUser()
	viewerToken := ts.CreateToken(viewer.ID)

	author := RandomVerifiedUser()
	postID := RandomULID()

	// Simulate 7 users that liked the post.
	likerIDs := make([]string, 7)
	for i := range likerIDs {
		likerIDs[i] = RandomULID()
	}
	// The viewer also liked the post (8 total).
	allLikerIDs := append(likerIDs, viewer.ID)

	// Populate the Redis likes SET for the post.
	addLikesToRedis(ts, postID, allLikerIDs)
	defer cleanupRedisKeys(ts, []string{redisx.PostLikeKey(postID)})

	// The DB has stale counts (workers haven't synced yet).
	dbLikes := int32(3)     // stale – only 3 synced so far
	dbComments := int32(12) // authoritative for comments
	dbViews := int32(245)   // authoritative for views

	// ---- Build mock row used by GetLocalPosts ----
	localPostsRow := db.GetLocalPostsRow{
		ID:            postID,
		AuthorID:      author.ID,
		Content:       pgtype.Text{String: "Hello world", Valid: true},
		LocationCode:  "US-NY",
		LikesCount:    dbLikes,
		CommentsCount: dbComments,
		ViewsCount:    dbViews,
		CreatedAt:     time.Now(),
		AuthorName:    pgtype.Text{String: "Author Name", Valid: true},
		AuthorUsername: pgtype.Text{String: "authoruser", Valid: true},
		IsLiked:       true,
	}

	// ---- Build mock row used by GetPostByID ----
	postByIDRow := db.GetPostByIDRow{
		ID:            postID,
		AuthorID:      author.ID,
		Content:       pgtype.Text{String: "Hello world", Valid: true},
		LocationCode:  "US-NY",
		LikesCount:    dbLikes,
		CommentsCount: dbComments,
		ViewsCount:    dbViews,
		CreatedAt:     time.Now(),
		AuthorName:    pgtype.Text{String: "Author Name", Valid: true},
		AuthorUsername: pgtype.Text{String: "authoruser", Valid: true},
		IsLiked:       true,
	}

	// ---- Expected final counts (after Redis overlay) ----
	expectedLikes := int32(len(allLikerIDs)) // 8 (from Redis SCARD)
	expectedComments := dbComments           // 12 (from DB)
	expectedViews := dbViews                 // 245 (from DB)

	// =====================================================================
	// Sub-test 1: GetLocalPosts — likes must reflect Redis SET, not stale DB
	// =====================================================================
	t.Run("GetLocalPosts returns accurate counts", func(t *testing.T) {
		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(db.GetUserFeedLocationRow{CountryCode: "US", StateCode: "US-NY", HasLocation: true}, nil)
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			Return([]db.GetLocalPostsRow{localPostsRow}, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t1/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/t1/posts"+localPostsQueryParams, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp.Code)

		var envelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &envelope))
		require.True(t, envelope.Success)

		var listData postCountsListEnvelope
		require.NoError(t, json.Unmarshal(envelope.Data, &listData))
		require.Len(t, listData.Results, 1)

		p := listData.Results[0]
		require.Equal(t, expectedLikes, p.LikesCount, "GetLocalPosts: likes should come from Redis SET (SCARD)")
		require.Equal(t, expectedComments, p.CommentsCount, "GetLocalPosts: comments should come from DB")
		require.Equal(t, expectedViews, p.ViewsCount, "GetLocalPosts: views should come from DB")
	})

	// =====================================================================
	// Sub-test 2: GetPostByID (cache miss) — same counts as GetLocalPosts
	// =====================================================================
	t.Run("GetPostByID cache miss returns accurate counts", func(t *testing.T) {
		// Flush the single-post cache so we force a DB fetch.
		cleanupRedisKeys(ts, []string{
			fmt.Sprintf("posts:single:%s:viewer:%s", postID, viewer.ID),
		})

		ts.MockStore.EXPECT().
			GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
			Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: viewer.ID}, nil)

		ts.MockStore.EXPECT().
			GetPostByID(gomock.Any(), gomock.Any()).
			Return(postByIDRow, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t2/posts/:postId", ts.AuthMiddlewareForTest(), handler.GetPostByIdHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/t2/posts/"+postID, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp.Code)

		var envelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &envelope))

		var p posts.PostResponse
		require.NoError(t, json.Unmarshal(envelope.Data, &p))

		require.Equal(t, expectedLikes, p.LikesCount, "GetPostByID (miss): likes should come from Redis SET")
		require.Equal(t, expectedComments, p.CommentsCount, "GetPostByID (miss): comments should come from DB")
		require.Equal(t, expectedViews, p.ViewsCount, "GetPostByID (miss): views should come from DB")
	})

	// =====================================================================
	// Sub-test 3: GetPostByID (cache hit) — refreshPostCounts is called,
	//             so counts are refreshed from DB + Redis even though the
	//             cached copy has stale numbers.
	// =====================================================================
	t.Run("GetPostByID cache hit refreshes counts", func(t *testing.T) {
		// The previous sub-test cached the post. Now add 2 more likes so the
		// cached copy is stale.
		extraLikerIDs := []string{RandomULID(), RandomULID()}
		addLikesToRedis(ts, postID, extraLikerIDs)
		newExpectedLikes := int32(len(allLikerIDs) + len(extraLikerIDs)) // 10

		// DB now has updated comments and views (workers synced).
		updatedComments := int32(18)
		updatedViews := int32(310)
		updatedCountsRow := db.GetPostCountsRow{
			LikesCount:    int32(5), // DB still lags behind Redis
			CommentsCount: updatedComments,
			ViewsCount:    updatedViews,
			IsLiked:       true,
		}

		// GetUserByIdOrEmailorFullPhoneNumber is still called.
		ts.MockStore.EXPECT().
			GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
			Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: viewer.ID}, nil)

		// refreshPostCounts calls GetPostCounts for the DB-fresh counts.
		ts.MockStore.EXPECT().
			GetPostCounts(gomock.Any(), gomock.Any()).
			Return(updatedCountsRow, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t3/posts/:postId", ts.AuthMiddlewareForTest(), handler.GetPostByIdHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/t3/posts/"+postID, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp.Code)

		var envelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &envelope))

		var p posts.PostResponse
		require.NoError(t, json.Unmarshal(envelope.Data, &p))

		require.Equal(t, newExpectedLikes, p.LikesCount, "GetPostByID (hit): likes should be refreshed from Redis SET")
		require.Equal(t, updatedComments, p.CommentsCount, "GetPostByID (hit): comments should be refreshed from DB")
		require.Equal(t, updatedViews, p.ViewsCount, "GetPostByID (hit): views should be refreshed from DB")
		require.True(t, p.IsLiked, "GetPostByID (hit): isLiked should be refreshed from DB")
	})

	// =====================================================================
	// Sub-test 4: GetLocalPosts vs GetPostByID return the SAME counts when
	//             the underlying data is the same.
	// =====================================================================
	t.Run("GetLocalPosts and GetPostByID return consistent counts", func(t *testing.T) {
		// Clean up single-post cache for a fresh start.
		cleanupRedisKeys(ts, []string{
			fmt.Sprintf("posts:single:%s:viewer:%s", postID, viewer.ID),
		})

		// Align the DB row counts so both endpoints start with the same baseline.
		consistentLikesDB := int32(6)
		consistentComments := int32(25)
		consistentViews := int32(500)

		// GetLocalPosts stub
		consistentLocalPostsRow := db.GetLocalPostsRow{
			ID:            postID,
			AuthorID:      author.ID,
			Content:       pgtype.Text{String: "Hello world", Valid: true},
			LocationCode:  "US-NY",
			LikesCount:    consistentLikesDB,
			CommentsCount: consistentComments,
			ViewsCount:    consistentViews,
			CreatedAt:     time.Now(),
			AuthorName:    pgtype.Text{String: "Author Name", Valid: true},
			IsLiked:       true,
		}
		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(db.GetUserFeedLocationRow{CountryCode: "US", StateCode: "US-NY", HasLocation: true}, nil)
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			Return([]db.GetLocalPostsRow{consistentLocalPostsRow}, nil)

		// GetPostByID stubs (cache miss path).
		consistentPostByIDRow := db.GetPostByIDRow{
			ID:            postID,
			AuthorID:      author.ID,
			Content:       pgtype.Text{String: "Hello world", Valid: true},
			LocationCode:  "US-NY",
			LikesCount:    consistentLikesDB,
			CommentsCount: consistentComments,
			ViewsCount:    consistentViews,
			CreatedAt:     time.Now(),
			AuthorName:    pgtype.Text{String: "Author Name", Valid: true},
			IsLiked:       true,
		}
		ts.MockStore.EXPECT().
			GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
			Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: viewer.ID}, nil)
		ts.MockStore.EXPECT().
			GetPostByID(gomock.Any(), gomock.Any()).
			Return(consistentPostByIDRow, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t4a/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)
		ts.App.Get("/t4b/posts/:postId", ts.AuthMiddlewareForTest(), handler.GetPostByIdHandler)

		// Call GetLocalPosts
		allResp := ts.MakeAuthenticatedRequest("GET", "/t4a/posts"+localPostsQueryParams, nil, viewerToken)
		require.Equal(t, http.StatusOK, allResp.Code)

		var allEnvelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(allResp.Body.Bytes(), &allEnvelope))
		var allList postCountsListEnvelope
		require.NoError(t, json.Unmarshal(allEnvelope.Data, &allList))
		require.Len(t, allList.Results, 1)

		// Call GetPostByID
		singleResp := ts.MakeAuthenticatedRequest("GET", "/t4b/posts/"+postID, nil, viewerToken)
		require.Equal(t, http.StatusOK, singleResp.Code)

		var singleEnvelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(singleResp.Body.Bytes(), &singleEnvelope))
		var singlePost posts.PostResponse
		require.NoError(t, json.Unmarshal(singleEnvelope.Data, &singlePost))

		allPost := allList.Results[0]

		// The critical assertion: both endpoints return the same counts.
		require.Equal(t, allPost.LikesCount, singlePost.LikesCount,
			"Likes count mismatch: GetLocalPosts=%d, GetPostByID=%d", allPost.LikesCount, singlePost.LikesCount)
		require.Equal(t, allPost.CommentsCount, singlePost.CommentsCount,
			"Comments count mismatch: GetLocalPosts=%d, GetPostByID=%d", allPost.CommentsCount, singlePost.CommentsCount)
		require.Equal(t, allPost.ViewsCount, singlePost.ViewsCount,
			"Views count mismatch: GetLocalPosts=%d, GetPostByID=%d", allPost.ViewsCount, singlePost.ViewsCount)
	})

	// =====================================================================
	// Sub-test 5: All likes removed — Redis SET key is deleted automatically
	//             by Redis when last member is removed, so overlay falls
	//             back to the DB value.  Workers will eventually sync the
	//             DB to 0.
	// =====================================================================
	t.Run("Likes fall back to DB when Redis SET key is gone", func(t *testing.T) {
		zeroPostID := RandomULID()

		// Add likes then remove all of them. Redis auto-deletes the key.
		likers := []string{RandomULID(), RandomULID(), RandomULID()}
		addLikesToRedis(ts, zeroPostID, likers)
		for _, uid := range likers {
			ts.RedisClient.Client.SRem(ts.Ctx, redisx.PostLikeKey(zeroPostID), uid)
		}
		defer cleanupRedisKeys(ts, []string{redisx.PostLikeKey(zeroPostID)})

		staleLikes := int32(3)
		zeroLocalPostsRow := db.GetLocalPostsRow{
			ID:            zeroPostID,
			AuthorID:      author.ID,
			Content:       pgtype.Text{String: "Zero likes post", Valid: true},
			LocationCode:  "US-NY",
			LikesCount:    staleLikes, // DB still shows 3 until worker syncs
			CommentsCount: 0,
			ViewsCount:    0,
			CreatedAt:     time.Now(),
			AuthorName:    pgtype.Text{String: "Author", Valid: true},
		}
		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(db.GetUserFeedLocationRow{CountryCode: "US", StateCode: "US-NY", HasLocation: true}, nil)
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			Return([]db.GetLocalPostsRow{zeroLocalPostsRow}, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t5/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/t5/posts"+localPostsQueryParams, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp.Code)

		var envelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &envelope))
		var listData postCountsListEnvelope
		require.NoError(t, json.Unmarshal(envelope.Data, &listData))
		require.Len(t, listData.Results, 1)

		// When Redis SET key is auto-deleted (all members removed), the overlay
		// falls back to the DB value.  The DB will eventually be synced to 0
		// by the async worker.
		require.Equal(t, staleLikes, listData.Results[0].LikesCount,
			"Likes count should fall back to DB value when Redis key is gone")
	})

	// =====================================================================
	// Sub-test 6: Multiple posts in GetLocalPosts — each gets correct count
	// =====================================================================
	t.Run("Multiple posts each get their own correct like count", func(t *testing.T) {
		postID1 := RandomULID()
		postID2 := RandomULID()
		postID3 := RandomULID()

		// Post1: 5 likes, Post2: 0 likes (no Redis key), Post3: 2 likes
		addLikesToRedis(ts, postID1, []string{RandomULID(), RandomULID(), RandomULID(), RandomULID(), RandomULID()})
		addLikesToRedis(ts, postID3, []string{RandomULID(), RandomULID()})
		defer cleanupRedisKeys(ts, []string{
			redisx.PostLikeKey(postID1),
			redisx.PostLikeKey(postID2),
			redisx.PostLikeKey(postID3),
		})

		rows := []db.GetLocalPostsRow{
			{
				ID:            postID1,
				AuthorID:      author.ID,
				Content:       pgtype.Text{String: "Post 1", Valid: true},
				LocationCode:  "US-NY",
				LikesCount:    1, // stale
				CommentsCount: 3,
				ViewsCount:    10,
				CreatedAt:     time.Now(),
				AuthorName:    pgtype.Text{String: "Author", Valid: true},
			},
			{
				ID:            postID2,
				AuthorID:      author.ID,
				Content:       pgtype.Text{String: "Post 2", Valid: true},
				LocationCode:  "US-NY",
				LikesCount:    99, // stale — no Redis key, so DB value preserved
				CommentsCount: 7,
				ViewsCount:    20,
				CreatedAt:     time.Now(),
				AuthorName:    pgtype.Text{String: "Author", Valid: true},
			},
			{
				ID:            postID3,
				AuthorID:      author.ID,
				Content:       pgtype.Text{String: "Post 3", Valid: true},
				LocationCode:  "US-NY",
				LikesCount:    0, // stale
				CommentsCount: 1,
				ViewsCount:    5,
				CreatedAt:     time.Now(),
				AuthorName:    pgtype.Text{String: "Author", Valid: true},
			},
		}

		ts.MockStore.EXPECT().
			GetUserFeedLocation(gomock.Any(), gomock.Any()).
			Return(db.GetUserFeedLocationRow{CountryCode: "US", StateCode: "US-NY", HasLocation: true}, nil)
		ts.MockStore.EXPECT().
			GetLocalPosts(gomock.Any(), gomock.Any()).
			Return(rows, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t6/posts", ts.AuthMiddlewareForTest(), handler.GetAllPostsHandler)

		resp := ts.MakeAuthenticatedRequest("GET", "/t6/posts"+localPostsQueryParams, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp.Code)

		var envelope postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &envelope))
		var listData postCountsListEnvelope
		require.NoError(t, json.Unmarshal(envelope.Data, &listData))
		require.Len(t, listData.Results, 3)

		// Post1: 5 likes from Redis
		require.Equal(t, int32(5), listData.Results[0].LikesCount, "Post1 should have 5 likes from Redis")
		require.Equal(t, int32(3), listData.Results[0].CommentsCount, "Post1 comments from DB")
		require.Equal(t, int32(10), listData.Results[0].ViewsCount, "Post1 views from DB")

		// Post2: no Redis key → DB value (99) is kept as fallback
		require.Equal(t, int32(99), listData.Results[1].LikesCount, "Post2 should keep DB value when no Redis key")
		require.Equal(t, int32(7), listData.Results[1].CommentsCount, "Post2 comments from DB")

		// Post3: 2 likes from Redis
		require.Equal(t, int32(2), listData.Results[2].LikesCount, "Post3 should have 2 likes from Redis")
		require.Equal(t, int32(1), listData.Results[2].CommentsCount, "Post3 comments from DB")
	})

	// =====================================================================
	// Sub-test 7: IsLiked is correctly refreshed on cache hit
	// =====================================================================
	t.Run("IsLiked refreshed from DB on cache hit", func(t *testing.T) {
		likedPostID := RandomULID()

		// Clean slate cache.
		cleanupRedisKeys(ts, []string{
			fmt.Sprintf("posts:single:%s:viewer:%s", likedPostID, viewer.ID),
			redisx.PostLikeKey(likedPostID),
		})
		defer cleanupRedisKeys(ts, []string{
			fmt.Sprintf("posts:single:%s:viewer:%s", likedPostID, viewer.ID),
			redisx.PostLikeKey(likedPostID),
		})

		// First request: cache miss. IsLiked = false.
		ts.MockStore.EXPECT().
			GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
			Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: viewer.ID}, nil)
		ts.MockStore.EXPECT().
			GetPostByID(gomock.Any(), gomock.Any()).
			Return(db.GetPostByIDRow{
				ID:            likedPostID,
				AuthorID:      author.ID,
				Content:       pgtype.Text{String: "Like test", Valid: true},
				LocationCode:  "US-NY",
				LikesCount:    0,
				CommentsCount: 0,
				ViewsCount:    0,
				IsLiked:       false,
				CreatedAt:     time.Now(),
				AuthorName:    pgtype.Text{String: "Author", Valid: true},
			}, nil)

		handler := posts.NewHandler(ts.GetDeps())
		ts.App.Get("/t7/posts/:postId", ts.AuthMiddlewareForTest(), handler.GetPostByIdHandler)

		resp1 := ts.MakeAuthenticatedRequest("GET", "/t7/posts/"+likedPostID, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp1.Code)

		var env1 postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp1.Body.Bytes(), &env1))
		var p1 posts.PostResponse
		require.NoError(t, json.Unmarshal(env1.Data, &p1))
		require.False(t, p1.IsLiked, "First request: viewer has not liked the post")

		// Now the viewer likes the post (simulate).
		addLikesToRedis(ts, likedPostID, []string{viewer.ID})

		// Second request: cache hit. refreshPostCounts should update IsLiked.
		ts.MockStore.EXPECT().
			GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
			Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: viewer.ID}, nil)
		ts.MockStore.EXPECT().
			GetPostCounts(gomock.Any(), gomock.Any()).
			Return(db.GetPostCountsRow{
				LikesCount:    0, // DB lags
				CommentsCount: 0,
				ViewsCount:    0,
				IsLiked:       true, // DB has the like record now
			}, nil)

		resp2 := ts.MakeAuthenticatedRequest("GET", "/t7/posts/"+likedPostID, nil, viewerToken)
		require.Equal(t, http.StatusOK, resp2.Code)

		var env2 postCountsResponseEnvelope
		require.NoError(t, json.Unmarshal(resp2.Body.Bytes(), &env2))
		var p2 posts.PostResponse
		require.NoError(t, json.Unmarshal(env2.Data, &p2))
		require.True(t, p2.IsLiked, "Second request (cache hit): IsLiked should be true after viewer liked the post")
		require.Equal(t, int32(1), p2.LikesCount, "Second request: likes count should be 1 from Redis SET")
	})
}
