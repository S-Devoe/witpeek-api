package helpers

import (
	"net"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgtype"
)

func GetUserRealIP(c *fiber.Ctx) string {
	// Check X-Forwarded-For header (could be comma separated)
	xff := c.Get("X-Forwarded-For")
	if xff != "" {
		ips := strings.Split(xff, ",")
		for _, ip := range ips {
			ip = strings.TrimSpace(ip)
			parsedIP := net.ParseIP(ip)
			if parsedIP != nil {
				return ip
			}
		}
	}

	// Check X-Real-IP header
	xrip := c.Get("X-Real-IP")
	if rip := net.ParseIP(xrip); rip != nil {
		return xrip
	}

	// Fallback to remote address
	ip := c.IP()

	return ip
}

func StringToPGText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: true}
}

func PGTextToString(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func PGTextToStringOrNil(t pgtype.Text) *string {
	if t.Valid {
		return &t.String
	}
	return nil
}

func StringOrNilToPGText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func PGTimestamptzToTimeOrNil(t pgtype.Timestamptz) *time.Time {
	if t.Valid {
		return &t.Time
	}
	return nil
}
