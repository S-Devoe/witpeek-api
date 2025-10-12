package news

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/witpeek/helpers/constants"
	"github.com/witpeek/helpers/responses"
	"github.com/witpeek/helpers/validator"
)

// @Summary Get News
// @Description Fetches news articles related to theft or robbery
// @Tags news
// @Produce json
// @Router /news [get]
// @Param country query string true "Country code to filter news articles(example: us, ng, ca)"
// @Security BearerAuth
func (h *Handler) GetNewsHandler(c *fiber.Ctx) error {

	var query GetNewsQuery
	if err := c.QueryParser(&query); err != nil {
		return responses.BadRequest(c, fmt.Errorf("Invalid query parameters: %w", err))
	}

	v := validator.New()
	validateGetNewsQuery(v, &query)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	cacheKey := fmt.Sprintf("news:theft_or_robbery:%s", query.Country)
	ttl := 15 * time.Minute
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	cached, err := h.Deps.RedisClient.Client.Get(goCtx, cacheKey).Result()
	if err == nil {
		var raw json.RawMessage = []byte(cached)
		return responses.OKResponse(c, raw, "News fetched successfully")
	}

	url := fmt.Sprintf("%s?&apiKey=%s&country=%s&q=theft%%20OR%%20robbery%%20crime", h.Deps.Config.NewsApiURL, h.Deps.Config.NewsApiKey, strings.ToLower(query.Country))
	resp, err := http.Get(url)
	if err != nil {
		return responses.ServerError(c, fmt.Errorf("Failed to fetch news: %v", err))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return responses.ServerError(c, fmt.Errorf("Failed to read response body: %v", err))
	}
	if err := h.Deps.RedisClient.Client.Set(goCtx, cacheKey, body, ttl).Err(); err != nil {
		h.Deps.Logger.PrintError(fmt.Errorf("Failed to set cache"), map[string]string{
			"cacheKey": cacheKey,
			"error":    err.Error(),
		})
	}
	var raw json.RawMessage = body

	return responses.OKResponse(c, raw, "News fetched successfully")
}
