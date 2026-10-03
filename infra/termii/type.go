package termiisender

type TermiiRequest struct {
	To       string `json:"to"`
	Sms      string `json:"sms"`
	ApiKey   string `json:"api_key"`
	SenderID string `json:"from"`
	Channel  string `json:"channel"`
	Type     string `json:"type"`
}

// TermiiResponse is the payload Termii returns from /api/sms/send. A rejected
// send can still come back with a 2xx status, so the message field is checked
// alongside the status code.
type TermiiResponse struct {
	MessageID string `json:"message_id"`
	Message   string `json:"message"`
	Balance   any    `json:"balance"`
	User      string `json:"user"`
	Code      string `json:"code"`
}
