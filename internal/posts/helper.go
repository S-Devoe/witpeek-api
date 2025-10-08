package posts

import "encoding/json"

func MarshalMediaData(media *MediaDataParams) ([]byte, error) {
	if media == nil {
		return nil, nil
	}
	return json.Marshal(media)
}

func UnmarshalMediaData(data []byte) (*MediaDataParams, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var media MediaDataParams
	if err := json.Unmarshal(data, &media); err != nil {
		return nil, err
	}
	return &media, nil
}
