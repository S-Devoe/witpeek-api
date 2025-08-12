package helpers

import (
	"fmt"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

const (
	DefaultLimit           = 10
	DefaultPage            = 1
	MaxLimit               = 100
	DefaultMaxTotalRecords = 100
)

type PaginationParams struct {
	Limit    int32
	Page     int32
	Offset   int32
	MaxPages int32
}

func GetPaginationParamsWithCap(ctx *fiber.Ctx, actualTotalRecords int) (PaginationParams, error) {
	cappedTotal := min(actualTotalRecords, DefaultMaxTotalRecords)

	limitStr := ctx.Query("limit", strconv.Itoa(DefaultLimit))
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		return PaginationParams{}, fmt.Errorf("invalid limit: must be a positive integer")
	}
	if limit > MaxLimit {
		return PaginationParams{}, fmt.Errorf("limit cannot exceed %d", MaxLimit)
	}

	pageStr := ctx.Query("page", strconv.Itoa(DefaultPage))
	page, err := strconv.Atoi(pageStr)
	if err != nil || page <= 0 {
		return PaginationParams{}, fmt.Errorf("invalid page: must be a positive integer")
	}

	maxPages := (cappedTotal + limit - 1) / limit
	if maxPages == 0 {
		maxPages = 1
	}

	if page > maxPages {
		return PaginationParams{}, fmt.Errorf("page cannot exceed %d based on available data", maxPages)
	}

	offset := (page - 1) * limit

	return PaginationParams{
		Limit:    int32(limit),
		Page:     int32(page),
		Offset:   int32(offset),
		MaxPages: int32(maxPages),
	}, nil
}

func GetPaginationParams(ctx *fiber.Ctx, totalRecords int) (PaginationParams, error) {
	limitStr := ctx.Query("limit", strconv.Itoa(DefaultLimit))
	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		return PaginationParams{}, fmt.Errorf("invalid limit: must be a positive integer")
	}
	if limit > MaxLimit {
		return PaginationParams{}, fmt.Errorf("limit cannot exceed %d", MaxLimit)
	}

	pageStr := ctx.Query("page", strconv.Itoa(DefaultPage))
	page, err := strconv.Atoi(pageStr)
	if err != nil || page <= 0 {
		return PaginationParams{}, fmt.Errorf("invalid page: must be a positive integer")
	}

	maxPages := (totalRecords + limit - 1) / limit
	if maxPages == 0 {
		maxPages = 1 // at least 1 page should be shown even with 0 results (depends on UX decision)
	}

	if page > maxPages {
		return PaginationParams{}, fmt.Errorf("page cannot exceed %d based on total records", maxPages)
	}

	offset := (page - 1) * limit

	return PaginationParams{
		Limit:    int32(limit),
		Page:     int32(page),
		Offset:   int32(offset),
		MaxPages: int32(maxPages),
	}, nil
}
