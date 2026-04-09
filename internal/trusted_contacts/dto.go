package trustedcontacts

import (
	"time"

	db "github.com/witpeek/internal/db/sqlc"
)

type TrustedContactResponse struct {
	ID                 string             `json:"id"`
	ContactID          string             `json:"contactId"`
	ContactName        *string            `json:"contactName"`
	ContactUsername    *string            `json:"contactUsername"`
	ContactImageUrl    *string            `json:"contactImageUrl"`
	ContactProfileType db.UserProfileType `json:"contactProfileType"`
	CreatedAt          time.Time          `json:"createdAt"`
}

type TrustedContactsListResponse struct {
	Results    []TrustedContactResponse `json:"results"`
	HasMore    bool                     `json:"hasMore"`
	NextCursor string                   `json:"nextCursor,omitempty"`
}

type MessageResponse struct {
	Message string `json:"message"`
}

const MaxTrustedContacts = 2000
