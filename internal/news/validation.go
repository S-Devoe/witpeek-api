package news

import "github.com/witpeek/helpers/validator"

type GetNewsQuery struct {
	Country string `query:"country" example:"us, ng, ca (enter only one country code)"`
}

func validateGetNewsQuery(v *validator.Validator, q *GetNewsQuery) {
	v.Check(q.Country != "", "country code must be provided")
}
