package news

import (
	"regexp"

	"github.com/witpeek/helpers/validator"
)

// countryCodeRX matches an ISO 3166-1 alpha-2 code ("us", "NG").
var countryCodeRX = regexp.MustCompile(`^[A-Za-z]{2}$`)

type GetNewsQuery struct {
	Country string `query:"country" example:"us, ng, ca (enter only one country code)"`
}

func validateGetNewsQuery(v *validator.Validator, q *GetNewsQuery) {
	v.Check(q.Country != "", "country code must be provided")
	if q.Country != "" {
		v.Check(countryCodeRX.MatchString(q.Country), "country must be a 2-letter country code (e.g. us, ng, ca)")
	}
}
