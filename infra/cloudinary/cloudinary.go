package cloudinary

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cloudinary/cloudinary-go/v2"
)

type ResourceType string

const (
	ResourceImage ResourceType = "image"
	ResourceVideo ResourceType = "video"
	ResourceRaw   ResourceType = "raw"
)

type Cloudinary struct {
	cld *cloudinary.Cloudinary
}

type UploadParams struct {
	FileName     string
	ResourceType ResourceType // "image", "video", "raw"
}

type SignedUpload struct {
	UploadURL    string `json:"uploadUrl"`
	PublicID     string `json:"publicId"`
	APIKey       string `json:"apiKey"`
	Timestamp    int64  `json:"timestamp"`
	Signature    string `json:"signature"`
	CloudName    string `json:"cloudName"`
	ResourceType string `json:"resourceType"`
}

func SetUpCloudinary(cloudName, apiKey, apiSecret string) (*Cloudinary, error) {
	cld, err := cloudinary.NewFromParams(cloudName, apiKey, apiSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Cloudinary: %w", err)
	}

	return &Cloudinary{cld: cld}, nil
}

func (c *Cloudinary) GenerateSignedUpload(params UploadParams) (*SignedUpload, error) {
	timestamp := time.Now().Unix()

	resourceType := params.ResourceType
	if resourceType == "" {
		resourceType = "image"
	}

	publicID := fmt.Sprintf("%s_%d", params.FileName, timestamp)
	toSign := map[string]string{
		"public_id": publicID,
		"timestamp": fmt.Sprintf("%d", timestamp),
	}

	sig := generateSignature(toSign, c.cld.Config.Cloud.APISecret)

	result := &SignedUpload{
		UploadURL:    fmt.Sprintf("https://api.cloudinary.com/v1_1/%s/%s/upload", c.cld.Config.Cloud.CloudName, params.ResourceType),
		PublicID:     publicID,
		APIKey:       c.cld.Config.Cloud.APIKey,
		Timestamp:    timestamp,
		Signature:    sig,
		CloudName:    c.cld.Config.Cloud.CloudName,
		ResourceType: string(resourceType),
	}

	return result, nil
}

func generateSignature(params map[string]string, apiSecret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var toSignParts []string
	for _, k := range keys {
		if params[k] != "" {
			toSignParts = append(toSignParts, k+"="+params[k])
		}
	}
	toSign := strings.Join(toSignParts, "&")

	toHash := toSign + apiSecret

	h := sha1.New()
	h.Write([]byte(toHash))
	return hex.EncodeToString(h.Sum(nil))
}
