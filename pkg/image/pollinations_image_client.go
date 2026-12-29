package image

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/drama-generator/backend/pkg/media"
)

// PollinationsImageClient implements ImageClient for the Pollinations AI image generation API.
// Supports text-to-image and reference-image generation (uploading local/base64 refs via media.pollinations.ai).
type PollinationsImageClient struct {
	BaseURL      string
	MediaBaseURL string
	APIKey       string
	Model        string
	StorageDir   string
	HTTPClient   *http.Client
}

func NewPollinationsImageClient(baseURL, apiKey, model string) *PollinationsImageClient {
	if baseURL == "" {
		baseURL = "https://gen.pollinations.ai"
	}
	if model == "" {
		model = "flux"
	}
	return &PollinationsImageClient{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		MediaBaseURL: media.DefaultPollinationsMediaBaseURL,
		APIKey:       apiKey,
		Model:        model,
		HTTPClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

func (c *PollinationsImageClient) GenerateImage(prompt string, opts ...ImageOption) (*ImageResult, error) {
	options := &ImageOptions{
		Width:  1280,
		Height: 720,
	}

	for _, opt := range opts {
		opt(options)
	}

	model := c.Model
	if options.Model != "" {
		model = options.Model
	}

	if options.Size != "" && options.Width == 1280 && options.Height == 720 {
		var w, h int
		if _, err := fmt.Sscanf(options.Size, "%dx%d", &w, &h); err == nil && w > 0 && h > 0 {
			options.Width = w
			options.Height = h
		}
	}

	encodedPrompt := url.PathEscape(prompt)
	params := url.Values{}
	params.Set("width", fmt.Sprintf("%d", options.Width))
	params.Set("height", fmt.Sprintf("%d", options.Height))
	params.Set("model", model)
	params.Set("nologo", "true")

	if options.Seed > 0 {
		params.Set("seed", fmt.Sprintf("%d", options.Seed))
	}

	// Upload reference images (up to 3) to Pollinations Media Storage for character/scene consistency.
	if len(options.ReferenceImages) > 0 {
		var refURLs []string
		for _, ref := range options.ReferenceImages {
			if ref == "" || len(refURLs) >= 3 {
				continue
			}
			uploaded, err := media.EnsurePublicMediaURL(c.HTTPClient, c.MediaBaseURL, c.APIKey, c.StorageDir, ref)
			if err != nil {
				return nil, fmt.Errorf("upload reference image to Pollinations media storage: %w", err)
			}
			refURLs = append(refURLs, uploaded)
		}
		if len(refURLs) > 0 {
			params.Set("image", strings.Join(refURLs, "|"))
		}
	}

	imageURL := fmt.Sprintf("%s/image/%s?%s", c.BaseURL, encodedPrompt, params.Encode())

	fmt.Printf("[Pollinations] Generating image with model %s (%dx%d, refs=%d)\n", model, options.Width, options.Height, len(options.ReferenceImages))

	req, err := http.NewRequest("GET", imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if c.APIKey != "" && c.APIKey != "free" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Pollinations API error (status %d): %s", resp.StatusCode, string(body))
	}

	tmpDir := os.TempDir()
	tmpFile, err := os.CreateTemp(tmpDir, "pollinations-*.png")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}

	if _, err := io.Copy(tmpFile, resp.Body); err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		return nil, fmt.Errorf("save image: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpFile.Name())
		return nil, fmt.Errorf("close temp file: %w", err)
	}

	absPath, _ := filepath.Abs(tmpFile.Name())

	return &ImageResult{
		Status:    "completed",
		ImageURL:  "file://" + absPath,
		Width:     options.Width,
		Height:    options.Height,
		Completed: true,
	}, nil
}

func (c *PollinationsImageClient) GetTaskStatus(taskID string) (*ImageResult, error) {
	return nil, fmt.Errorf("not supported for Pollinations AI (synchronous generation)")
}
