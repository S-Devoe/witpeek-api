package validations

import "github.com/witpeek/helpers/validator"

func ValidateEmail(v *validator.Validator, email string) {
	v.Check(email != "", "please enter a valid email")
	v.Check(validator.Matches(email, validator.EmailRegex), "please enter a valid email address")

}
