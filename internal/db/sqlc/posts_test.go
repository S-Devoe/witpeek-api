package db

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func createNewPost(t *testing.T) Post {
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	user := CreateRandomUserWithName(t)

	mediaData := map[string]interface{}{
		"fileUrl":  "https://example.com/files/picture.png",
		"name":     "picture.png",
		"mimeType": "image/jpg",
		"fileType": "image",
	}

	mediaDataJSON, err := json.Marshal(mediaData)
	require.NoError(t, err)

	arg := &CreatePostParams{
		ID:           id.String(),
		AuthorID:     user.ID,
		Content:      helpers.StringToPGText("Hello, world! This is my first post."),
		PostType:     "local",
		LocationCode: "NG-LA", // Example location code, Lagos, Nigeria used
		Latitude:     6.95432,
		Longitude:    3.34321,
		MediaData:    mediaDataJSON,
	}

	post, err := testStore.CreatePost(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, post)
	require.Equal(t, arg.ID, post.ID)
	require.Equal(t, arg.AuthorID, post.AuthorID)
	require.Equal(t, arg.Content, post.Content)
	require.Equal(t, arg.PostType, post.PostType)
	require.Equal(t, arg.LocationCode, post.LocationCode)
	require.NotEmpty(t, post.MediaData)
	require.NotEmpty(t, post.CreatedAt)

	return Post{
		ID:            post.ID,
		AuthorID:      post.AuthorID,
		Content:       post.Content,
		PostType:      post.PostType,
		MediaData:     post.MediaData,
		CreatedAt:     post.CreatedAt,
		LocationCode:  post.LocationCode,
		ViewsCount:    0, // for newly created post, counts are zero
		LikesCount:    0,
		CommentsCount: 0,
	}
}

func TestCreatePost(t *testing.T) {

	post := createNewPost(t)

	require.NotEmpty(t, post)
}

func TestCreatePostMetrics(t *testing.T) {

	post := createNewPost(t)
	require.NotEmpty(t, post)
	arg := &CreatePostMetricsParams{
		PostID:     post.ID,
		MetricType: helpers.StringToPGText("like"),
		Delta:      1,
	}

	metrics, err := testStore.CreatePostMetrics(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, metrics)
	require.Equal(t, arg.PostID, metrics.PostID)
	require.Equal(t, arg.MetricType, metrics.MetricType)
	require.Equal(t, arg.Delta, metrics.Delta)
	require.NotEmpty(t, metrics.ID)
	require.NotEmpty(t, metrics.CreatedAt)
}

func TestGetPostByID(t *testing.T) {
	post := createNewPost(t)
	require.NotEmpty(t, post)

	arg := &GetPostByIDParams{
		ID: post.ID,
	}
	retrievedPost, err := testStore.GetPostByID(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, retrievedPost)
	require.Equal(t, post.ID, retrievedPost.ID)
	require.Equal(t, post.AuthorID, retrievedPost.AuthorID)
	require.Equal(t, post.Content, retrievedPost.Content)
	require.Equal(t, post.PostType, retrievedPost.PostType)
	require.Equal(t, post.LocationCode, retrievedPost.LocationCode)
	require.Equal(t, post.ViewsCount, retrievedPost.ViewsCount)
	require.Equal(t, post.LikesCount, retrievedPost.LikesCount)
	require.Equal(t, post.CommentsCount, retrievedPost.CommentsCount)
	require.NotEmpty(t, retrievedPost.MediaData)
	require.NotEmpty(t, retrievedPost.CreatedAt)

	// Verify media data
	var mediaData map[string]interface{}
	err = json.Unmarshal(retrievedPost.MediaData, &mediaData)

	require.NoError(t, err)
	require.Equal(t, "https://example.com/files/picture.png", mediaData["fileUrl"])
	require.Equal(t, "picture.png", mediaData["name"])
	require.Equal(t, "image/jpg", mediaData["mimeType"])
	require.Equal(t, "image", mediaData["fileType"])
}

func createNewPostWithAuthor(t *testing.T, authorID string) Post {
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	mediaData := map[string]interface{}{
		"fileUrl":  "https://example.com/files/picture.png",
		"name":     "picture.png",
		"mimeType": "image/jpg",
		"fileType": "image",
	}

	mediaDataJSON, err := json.Marshal(mediaData)
	require.NoError(t, err)

	arg := &CreatePostParams{
		ID:           id.String(),
		AuthorID:     authorID,
		Content:      helpers.StringToPGText("Hello, world! This is my post."),
		PostType:     PostLocationTypeLocal,
		LocationCode: "NG-LA",
		Latitude:     6.95432,
		Longitude:    3.34321,
		MediaData:    mediaDataJSON,
	}

	post, err := testStore.CreatePost(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, post)

	return Post{
		ID:            post.ID,
		AuthorID:      post.AuthorID,
		Content:       post.Content,
		PostType:      post.PostType,
		MediaData:     post.MediaData,
		CreatedAt:     post.CreatedAt,
		LocationCode:  post.LocationCode,
		ViewsCount:    0,
		LikesCount:    0,
		CommentsCount: 0,
	}
}

func TestGetPostsByAuthorID(t *testing.T) {
	user := CreateRandomUserWithName(t)

	// Create multiple posts with the same AuthorID
	var createdPosts []Post
	for range [5]struct{}{} {
		post := createNewPostWithAuthor(t, user.ID)
		createdPosts = append(createdPosts, post)
	}

	arg := &GetPostsByAuthorIDParams{
		AuthorID: user.ID,
		Limit:    5,
		Offset:   0,
	}

	posts, err := testStore.GetPostsByAuthorID(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, posts)

	for _, createdPost := range createdPosts {
		found := false
		for _, p := range posts {
			if p.ID == createdPost.ID {
				found = true
				require.Equal(t, createdPost.AuthorID, p.AuthorID)
				require.Equal(t, createdPost.Content, p.Content)
				require.Equal(t, createdPost.PostType, p.PostType)
				require.Equal(t, createdPost.LocationCode, p.LocationCode)
				require.Equal(t, createdPost.ViewsCount, p.ViewsCount)
				require.Equal(t, createdPost.LikesCount, p.LikesCount)
				require.Equal(t, createdPost.CommentsCount, p.CommentsCount)
				require.NotEmpty(t, p.MediaData)
				require.NotEmpty(t, p.CreatedAt)
				break
			}
		}
		require.True(t, found, "Post with ID %s not found in retrieved posts", createdPost.ID)
	}

	require.LessOrEqual(t, len(posts), int(arg.Limit))

}

func TestGetAllPosts(t *testing.T) {

	user := CreateRandomUserWithName(t)

	// Create multiple posts to ensure there are posts in the database
	for range [15]struct{}{} {
		createNewPostWithAuthor(t, user.ID)
	}

	posts, err := testStore.GetAllPosts(context.Background(), GetAllPostsParams{
		Limit: 10,
		PostType: NullPostLocationType{
			PostLocationType: PostLocationTypeLocal,
			Valid:            true,
		},
		LocationCode: "NG-LA",
		Cursor:       "01K71MZXT7TVBHQF5VP5X7X06Z",
	})
	require.NoError(t, err)
	require.NotEmpty(t, posts)
	require.LessOrEqual(t, len(posts), 10)

}

func TestGetAllPostsWithNoFilter(t *testing.T) {

	user := CreateRandomUserWithName(t)
	for range [15]struct{}{} {
		createNewPostWithAuthor(t, user.ID)
	}

	posts, err := testStore.GetAllPosts(context.Background(), GetAllPostsParams{
		Limit: 10,
	})
	require.NoError(t, err)
	require.NotEmpty(t, posts)
	require.LessOrEqual(t, len(posts), 10)

}

func createNewComment(t *testing.T, postID, authorID string) Comment {
	id, err := helpers.GenerateULID()
	require.NoError(t, err)
	arg := &CreateCommentParams{
		ID:       id.String(),
		PostID:   postID,
		AuthorID: authorID,
		Content:  "This is a comment on the post.",
	}

	comment, err := testStore.CreateComment(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, comment)

	return Comment{
		ID:        comment.ID,
		PostID:    comment.PostID,
		AuthorID:  comment.AuthorID,
		Content:   comment.Content,
		CreatedAt: comment.CreatedAt,
	}
}

func TestCreateComment(t *testing.T) {
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	comment := createNewComment(t, post.ID, user.ID)
	require.NotEmpty(t, comment)
}

func TestGetCommentsByPostID(t *testing.T) {
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	// Create multiple comments for the post
	for i := 0; i < 5; i++ {
		createNewComment(t, post.ID, user.ID)
	}

	arg := &GetCommentsByPostIDParams{
		PostID:        post.ID,
		Limit:         10,
		CurrentUserID: user.ID,
	}

	comments, err := testStore.GetCommentsByPostID(context.Background(), *arg)
	require.NoError(t, err)
	require.NotEmpty(t, comments)

	for _, comment := range comments {
		require.Equal(t, post.ID, comment.PostID)
		require.NotEmpty(t, comment.AuthorID)
		require.NotEmpty(t, comment.Content)
		require.NotEmpty(t, comment.CreatedAt)
	}
}

func TestLikePost(t *testing.T) {
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	arg := &LikePostParams{
		PostID: post.ID,
		UserID: user.ID,
	}

	err := testStore.LikePost(context.Background(), *arg)
	require.NoError(t, err)

	get_post_arg := &GetPostByIDParams{
		ID:            post.ID,
		CurrentUserID: helpers.StringToPGText(user.ID),
	}
	// Verify that the like was recorded
	liked_post, err := testStore.GetPostByID(context.Background(), *get_post_arg)
	require.NoError(t, err)
	require.True(t, liked_post.IsLiked)
}

func TestUnlikePost(t *testing.T) {
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	likeArg := &LikePostParams{
		PostID: post.ID,
		UserID: user.ID,
	}
	err := testStore.LikePost(context.Background(), *likeArg)
	require.NoError(t, err)

	unlikeArg := &UnlikePostParams{
		PostID: post.ID,
		UserID: user.ID,
	}
	err = testStore.UnlikePost(context.Background(), *unlikeArg)
	require.NoError(t, err)

	get_post_arg := &GetPostByIDParams{
		ID:            post.ID,
		CurrentUserID: helpers.StringToPGText(user.ID),
	}
	// Verify that the unlike was recorded
	unliked_post, err := testStore.GetPostByID(context.Background(), *get_post_arg)
	require.NoError(t, err)
	require.False(t, unliked_post.IsLiked)
}

func TestIncrementPostViews(t *testing.T) {
	post := createNewPost(t)

	err := testStore.IncrementPostViewCount(context.Background(), post.ID)
	require.NoError(t, err)

	viewed_post, err := testStore.GetPostByID(context.Background(), GetPostByIDParams{
		ID: post.ID,
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), viewed_post.ViewsCount)
}

func TestIncrementPostCommentsCount(t *testing.T) {
	post := createNewPost(t)
	err := testStore.IncrementPostCommentCount(context.Background(), post.ID)
	require.NoError(t, err)

	updated_post, err := testStore.GetPostByID(context.Background(), GetPostByIDParams{
		ID: post.ID,
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), updated_post.CommentsCount)
}

func TestDecrementPostCommentsCount(t *testing.T) {
	post := createNewPost(t)
	err := testStore.DecrementPostCommentCount(context.Background(), post.ID)
	require.NoError(t, err)

	updated_post, err := testStore.GetPostByID(context.Background(), GetPostByIDParams{
		ID: post.ID,
	})
	require.NoError(t, err)
	require.Equal(t, int32(0), updated_post.CommentsCount)
}

func TestIncrementPostLikesCount(t *testing.T) {
	post := createNewPost(t)
	err := testStore.IncrementPostLikeCount(context.Background(), post.ID)
	require.NoError(t, err)

	updated_post, err := testStore.GetPostByID(context.Background(), GetPostByIDParams{
		ID: post.ID,
	})
	require.NoError(t, err)
	require.Equal(t, int32(1), updated_post.LikesCount)
}

func TestDecrementPostLikesCount(t *testing.T) {
	post := createNewPost(t)

	err := testStore.IncrementPostLikeCount(context.Background(), post.ID)
	require.NoError(t, err)

	err = testStore.DecrementPostLikeCount(context.Background(), post.ID)
	require.NoError(t, err)

	updated_post, err := testStore.GetPostByID(context.Background(), GetPostByIDParams{
		ID: post.ID,
	})
	require.NoError(t, err)
	require.Equal(t, int32(0), updated_post.LikesCount)
}

func TestLikeComment(t *testing.T) {
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	new_comment := createNewComment(t, post.ID, user.ID)

	arg := &LikeCommentParams{
		CommentID: new_comment.ID,
		UserID:    user.ID,
	}

	err := testStore.LikeComment(context.Background(), *arg)
	require.NoError(t, err)
}

func TestUnlikeComment(t *testing.T) {
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	new_comment := createNewComment(t, post.ID, user.ID)

	likeArg := &LikeCommentParams{
		CommentID: new_comment.ID,
		UserID:    user.ID,
	}
	err := testStore.LikeComment(context.Background(), *likeArg)
	require.NoError(t, err)

	unlikeArg := &UnlikeCommentParams{
		CommentID: new_comment.ID,
		UserID:    user.ID,
	}
	err = testStore.UnlikeComment(context.Background(), *unlikeArg)
	require.NoError(t, err)
}
