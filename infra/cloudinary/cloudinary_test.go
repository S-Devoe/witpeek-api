package cloudinary

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSanitizeFileName(t *testing.T) {
	cases := map[string]string{
		"photo.jpg":                       "photo",
		"../../other_user/avatar.png":     "avatar",
		`..\..\evil.png`:                  "evil",
		"a&timestamp=1&b.jpg":             "a_timestamp_1_b",
		"my holiday pic (1).jpeg":         "my_holiday_pic_1",
		"":                                "file",
		"///":                             "file",
		strings.Repeat("x", 200) + ".png": strings.Repeat("x", 60),
	}
	for in, want := range cases {
		require.Equal(t, want, sanitizeFileName(in), "input %q", in)
	}
}

func TestGenerateSignedUpload(t *testing.T) {
	c, err := SetUpCloudinary("demo", "key", "secret")
	require.NoError(t, err)

	up, err := c.GenerateSignedUpload(UploadParams{OwnerID: "U1", FileName: "../x&y.png", ResourceType: ResourceImage})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(up.PublicID, "users/U1/x_y_"), up.PublicID)
	require.Empty(t, up.Params)
	require.Equal(t, generateSignature(map[string]string{
		"public_id": up.PublicID,
		"timestamp": itoa(up.Timestamp),
	}, "secret"), up.Signature)

	up, err = c.GenerateSignedUpload(UploadParams{OwnerID: "U1", FileName: "a", ResourceType: ResourceRaw, RestrictFormats: true})
	require.NoError(t, err)
	require.Equal(t, AllowedFormats[ResourceRaw], up.Params["allowed_formats"])
	require.Equal(t, generateSignature(map[string]string{
		"public_id":       up.PublicID,
		"timestamp":       itoa(up.Timestamp),
		"allowed_formats": AllowedFormats[ResourceRaw],
	}, "secret"), up.Signature)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
