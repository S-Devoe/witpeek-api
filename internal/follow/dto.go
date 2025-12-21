package follow

import (
	"time"
)

type GetUserFollowsDetailsRows struct {
	UserID    string    `json:"userId"`
	Username  *string   `json:"username"`
	Name      *string   `json:"name"`
	ImageUrl  *string   `json:"imageUrl"`
	CreatedAt time.Time `json:"createdAt"`
	ID        string    `json:"id"`
}

type UserFollowsResponse struct {
	Results    []GetUserFollowsDetailsRows `json:"results"`
	HasMore    bool                        `json:"hasMore"`
	NextCursor string                      `json:"nextCursor,omitempty"`
}
