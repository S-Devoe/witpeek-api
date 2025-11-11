package getstream

import stream "github.com/GetStream/stream-go2/v8"

type GetStreamClient struct {
	client *stream.Client
}

func NewGetStreamClient(key, secret string) (*GetStreamClient, error) {
	client, err := stream.New(key, secret)
	if err != nil {
		return nil, err
	}
	return &GetStreamClient{
		client: client,
	}, nil
}
