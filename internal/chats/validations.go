package chats

import (
	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers/validator"
)

func validateCreatePersonalChatRequest(v *validator.Validator, req CreatePersonalChatRequest) {
	v.Check(req.ToUserID != "", "toUserId must be provided")
	_, err := ulid.Parse(req.ToUserID)
	if err != nil {
		v.Check(false, "toUserId must be a valid ULID")
	}

}

func validateGetPaginatedMessagesParams(v *validator.Validator, chatID string, cursor string) {
	v.Check(chatID != "", "chatId must be provided")
	_, err := ulid.Parse(chatID)
	if err != nil {
		v.Check(false, "chatId must be a valid ULID")
	}

	if cursor != "" {
		_, err := ulid.Parse(cursor)
		if err != nil {
			v.Check(false, "cursor must be a valid ULID")
		}
	}
}
