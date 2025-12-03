package termiisender

type TermiiRequest struct {
	To       string `json:"to"`
	Sms      string `json:"sms"`
	ApiKey   string `json:"api_key"`
	SenderID string `json:"from"`
	Channel  string `json:"channel"`
	Type     string `json:"type"`
}
