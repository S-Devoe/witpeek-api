package termiisender

type Client struct {
	termiiApiKey   string
	termiiBaseUrl  string
	termiiSenderID string
}

func NewClient(termiiApiKey, termiiBaseUrl, termiiSenderID string) *Client {
	return &Client{
		termiiApiKey:   termiiApiKey,
		termiiBaseUrl:  termiiBaseUrl,
		termiiSenderID: termiiSenderID,
	}
}
