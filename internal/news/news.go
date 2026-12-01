package news

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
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
func (h *Handler) GetNewsHandler(c fiber.Ctx) error {

	var query GetNewsQuery
	if err := c.Bind().Query(&query); err != nil {
		return responses.BadRequest(c, fmt.Errorf("Invalid query parameters: %w", err))
	}

	v := validator.New()
	validateGetNewsQuery(v, &query)
	if !v.Valid() {
		return responses.ValidationFailed(c, v.Errors)
	}

	country := strings.ToLower(query.Country)
	cacheKey := fmt.Sprintf("news:theft_or_robbery:%s", country)
	ttl := 15 * time.Minute
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	cached, err := h.Deps.RedisClient.Client.Get(goCtx, cacheKey).Result()
	if err == nil {
		var raw json.RawMessage = []byte(cached)
		return responses.OKResponse(c, raw, "News fetched successfully")
	}

	// Build the query with url.Values so user input can't add parameters.
	params := url.Values{}
	params.Set("apiKey", h.Deps.Config.NewsApiKey)
	params.Set("country", country)
	params.Set("q", "theft OR robbery crime")
	req, err := http.NewRequestWithContext(goCtx, http.MethodGet, h.Deps.Config.NewsApiURL+"?"+params.Encode(), nil)
	if err != nil {
		return responses.ServerError(c, errors.New("failed to build news request"))
	}
	resp, err := newsHTTPClient.Do(req)
	if err != nil {
		// Don't wrap err: it contains the request URL, which carries the API key.
		return responses.ServerError(c, errors.New("failed to fetch news"))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
	if err != nil {
		return responses.ServerError(c, errors.New("failed to read news response"))
	}
	if resp.StatusCode != http.StatusOK || !json.Valid(body) {
		h.Deps.Logger.PrintError(fmt.Errorf("news API returned status %d", resp.StatusCode), map[string]string{
			"country": country,
		})
		return responses.ServerError(c, errors.New("news provider unavailable"))
	}

	// Only cache successful responses.
	if err := h.Deps.RedisClient.Client.Set(goCtx, cacheKey, body, ttl).Err(); err != nil {
		h.Deps.Logger.PrintError(fmt.Errorf("Failed to set cache"), map[string]string{
			"cacheKey": cacheKey,
			"error":    err.Error(),
		})
	}
	var raw json.RawMessage = body

	return responses.OKResponse(c, raw, "News fetched successfully")
}

var newsHTTPClient = &http.Client{Timeout: 8 * time.Second}
