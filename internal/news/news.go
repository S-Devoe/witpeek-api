package news

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
)

// @Summary Get News
// @Description Fetches news articles related to theft or robbery
// @Tags news
// @Produce json
// @Router /news [get]
// @Security ApiKeyAuth
func (h *Handler) GetNewsHandler(c *fiber.Ctx) error {

	cacheKey := "news:theft_or_robbery"
	ttl := 15 * time.Minute
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	// Check if cache exists
	cached, err := h.Deps.RedisClient.Get(goCtx, cacheKey).Result()
	if err == nil {
		// Cache hit – return cached JSON
		var raw json.RawMessage = []byte(cached)
		return responses.OKResponse(c, raw, "News fetched successfully")
	}

	url := fmt.Sprintf("%s?&apiKey=%s&country=us&q=theft%%20OR%%20robbery%%20crime", h.Deps.Config.NewsApiURL, h.Deps.Config.NewsApiKey)
	resp, err := http.Get(url)
	if err != nil {
		return responses.ServerError(c, fmt.Errorf("Failed to fetch news: %v", err))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return responses.ServerError(c, fmt.Errorf("Failed to read response body: %v", err))
	}
	if err := h.Deps.RedisClient.Set(goCtx, cacheKey, body, ttl).Err(); err != nil {
		h.Deps.Logger.PrintError(fmt.Errorf("Failed to set cache"), map[string]string{
			"cacheKey": cacheKey,
			"error":    err.Error(),
		})
	}
	var raw json.RawMessage = body

	return responses.OKResponse(c, raw, "News fetched successfully")
}
