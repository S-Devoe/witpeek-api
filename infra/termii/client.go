package termiisender

type Client struct {
	termiiApiKey  string
	termiiBaseUrl string
}

func NewClient(termiiApiKey, termiiBaseUrl string) *Client {
	return &Client{
		termiiApiKey:  termiiApiKey,
		termiiBaseUrl: termiiBaseUrl,
	}
}
