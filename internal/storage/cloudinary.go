package storage

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const cloudinaryFolder = "social-network"

// Cloudinary uploads photos with Cloudinary's signed upload API
// (https://cloudinary.com/documentation/image_upload_api_reference).
type Cloudinary struct {
	cloudName string
	apiKey    string
	apiSecret string
	baseURL   string
	client    *http.Client
	now       func() time.Time
}

// NewCloudinary reads the credentials from a CLOUDINARY_URL, which the
// Cloudinary console shows as cloudinary://<api_key>:<api_secret>@<cloud_name>.
func NewCloudinary(cloudinaryURL string) (*Cloudinary, error) {
	parsed, err := url.Parse(cloudinaryURL)
	if err != nil || parsed.Scheme != "cloudinary" {
		return nil, fmt.Errorf("CLOUDINARY_URL must be cloudinary://<api_key>:<api_secret>@<cloud_name>")
	}

	apiSecret, _ := parsed.User.Password()
	if parsed.User.Username() == "" || apiSecret == "" || parsed.Host == "" {
		return nil, fmt.Errorf("CLOUDINARY_URL must be cloudinary://<api_key>:<api_secret>@<cloud_name>")
	}

	return &Cloudinary{
		cloudName: parsed.Host,
		apiKey:    parsed.User.Username(),
		apiSecret: apiSecret,
		baseURL:   "https://api.cloudinary.com",
		client:    &http.Client{Timeout: 30 * time.Second},
		now:       time.Now,
	}, nil
}

func (c *Cloudinary) Save(ctx context.Context, photo io.Reader, name string) (Stored, error) {
	params := map[string]string{
		"folder":    cloudinaryFolder,
		"public_id": name,
		"timestamp": strconv.FormatInt(c.now().Unix(), 10),
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range params {
		if err := writer.WriteField(key, value); err != nil {
			return Stored{}, err
		}
	}
	for key, value := range map[string]string{"api_key": c.apiKey, "signature": c.sign(params)} {
		if err := writer.WriteField(key, value); err != nil {
			return Stored{}, err
		}
	}
	part, err := writer.CreateFormFile("file", name)
	if err != nil {
		return Stored{}, err
	}
	if _, err := io.Copy(part, photo); err != nil {
		return Stored{}, err
	}
	if err := writer.Close(); err != nil {
		return Stored{}, err
	}

	endpoint := fmt.Sprintf("%s/v1_1/%s/image/upload", c.baseURL, c.cloudName)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return Stored{}, err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())

	response, err := c.client.Do(request)
	if err != nil {
		return Stored{}, fmt.Errorf("uploading to cloudinary: %w", err)
	}
	defer response.Body.Close() //nolint:errcheck // only read

	var result struct {
		SecureURL string `json:"secure_url"`
		Error     struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return Stored{}, fmt.Errorf("cloudinary answered %d: %w", response.StatusCode, err)
	}
	if response.StatusCode != http.StatusOK || result.SecureURL == "" {
		return Stored{}, fmt.Errorf("cloudinary answered %d: %s", response.StatusCode, result.Error.Message)
	}

	return Stored{URL: result.SecureURL}, nil
}

// sign is the SHA-1 of the parameters sorted by name, joined as a query
// string without escaping, followed by the API secret.
func (c *Cloudinary) sign(params map[string]string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	pairs := make([]string, len(keys))
	for i, key := range keys {
		pairs[i] = key + "=" + params[key]
	}

	sum := sha1.Sum([]byte(strings.Join(pairs, "&") + c.apiSecret))
	return hex.EncodeToString(sum[:])
}
