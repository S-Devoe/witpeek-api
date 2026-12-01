package cloudinary

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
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
	// OwnerID namespaces the upload under users/<OwnerID>/ so one user can't
	// pick a path that overwrites or collides with someone else's file.
	OwnerID      string
	FileName     string
	ResourceType ResourceType // "image", "video", "raw"
	// RestrictFormats also signs allowed_formats. The client must then send
	// every entry of SignedUpload.Params to Cloudinary, or the upload fails.
	RestrictFormats bool
}

// AllowedFormats lists the file extensions accepted per resource type when
// format restrictions are enabled. Audio is uploaded as "video" in Cloudinary.
var AllowedFormats = map[ResourceType]string{
	ResourceImage: "jpg,jpeg,png,webp,gif,heic,heif",
	ResourceVideo: "mp4,mov,m4v,webm,3gp,mp3,m4a,aac,wav,ogg",
	ResourceRaw:   "pdf,doc,docx,xls,xlsx,ppt,pptx,txt,csv",
}

var unsafeNameChars = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// sanitizeFileName keeps a short, path-free, signature-safe base name: no "/"
// (folders), "&" or "=" (extra signed params), or extension.
func sanitizeFileName(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSuffix(name, path.Ext(name))
	name = unsafeNameChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, "_")
	if len(name) > 60 {
		name = name[:60]
	}
	if name == "" {
		name = "file"
	}
	return name
}

type SignedUpload struct {
	UploadURL    string `json:"uploadUrl" example:"https://api.cloudinary.com/v1_1/demo/image/upload"`
	PublicID     string `json:"publicId" example:"users/01JD3Q9ZK8V7TQ4XG2N6M5R1HB/avatar_1764579600"`
	APIKey       string `json:"apiKey" example:"123456789012345"`
	Timestamp    int64  `json:"timestamp" example:"1764579600"`
	Signature    string `json:"signature" example:"a94a8fe5ccb19ba61c4c0873d391e987982fbbd3"`
	CloudName    string `json:"cloudName" example:"demo"`
	ResourceType string `json:"resourceType" example:"image"`
	// Params are extra signed parameters the client must send to Cloudinary
	// unchanged (empty unless format restrictions are enabled).
	Params map[string]string `json:"params,omitempty"`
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

	publicID := fmt.Sprintf("users/%s/%s_%d", params.OwnerID, sanitizeFileName(params.FileName), timestamp)
	toSign := map[string]string{
		"public_id": publicID,
		"timestamp": fmt.Sprintf("%d", timestamp),
	}
	var extra map[string]string
	if params.RestrictFormats {
		if formats, ok := AllowedFormats[resourceType]; ok {
			extra = map[string]string{"allowed_formats": formats}
			toSign["allowed_formats"] = formats
		}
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
		Params:       extra,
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
