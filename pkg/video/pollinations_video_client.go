package video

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
	"github.com/google/uuid"
)

type PollinationsVideoClient struct {
	BaseURL      string
	MediaBaseURL string
	APIKey       string
	Model        string
	HTTPClient   *http.Client
	StorageDir   string
}

func NewPollinationsVideoClient(baseURL, apiKey, model, storageDir string) *PollinationsVideoClient {
	if baseURL == "" {
		baseURL = "https://gen.pollinations.ai"
	}
	return &PollinationsVideoClient{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		MediaBaseURL: media.DefaultPollinationsMediaBaseURL,
		APIKey:       apiKey,
		Model:        model,
		StorageDir:   storageDir,
		HTTPClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

func (c *PollinationsVideoClient) GenerateVideo(imageURL, prompt string, opts ...VideoOption) (*VideoResult, error) {
	options := &VideoOptions{}
	for _, opt := range opts {
		opt(options)
	}

	model := c.Model
	if options.Model != "" {
		model = options.Model
	}
	if model == "" {
		model = "alibaba/wan-2.2-fast"
	}

	params := url.Values{}
	params.Set("model", model)

	if options.Duration > 0 {
		params.Set("duration", fmt.Sprintf("%d", options.Duration))
	}
	if options.AspectRatio != "" && options.AspectRatio != "adaptive" {
		params.Set("aspectRatio", options.AspectRatio)
	}
	if options.Resolution != "" {
		params.Set("resolution", options.Resolution)
	}
	if options.Seed != 0 {
		params.Set("seed", fmt.Sprintf("%d", options.Seed))
	}
	if options.GenerateAudio {
		params.Set("audio", "true")
	}

	// Upload frame images (single or first/last) to Pollinations Media Storage if local/base64.
	var frameURLs []string
	if options.FirstFrameURL != "" {
		uploaded, err := media.EnsurePublicMediaURL(c.HTTPClient, c.MediaBaseURL, c.APIKey, c.StorageDir, options.FirstFrameURL)
		if err != nil {
			return nil, fmt.Errorf("upload first frame to Pollinations media storage: %w", err)
		}
		frameURLs = append(frameURLs, uploaded)
		if options.LastFrameURL != "" {
			uploadedLast, err := media.EnsurePublicMediaURL(c.HTTPClient, c.MediaBaseURL, c.APIKey, c.StorageDir, options.LastFrameURL)
			if err != nil {
				return nil, fmt.Errorf("upload last frame to Pollinations media storage: %w", err)
			}
			frameURLs = append(frameURLs, uploadedLast)
		}
	} else if imageURL != "" {
		uploaded, err := media.EnsurePublicMediaURL(c.HTTPClient, c.MediaBaseURL, c.APIKey, c.StorageDir, imageURL)
		if err != nil {
			return nil, fmt.Errorf("upload image to Pollinations media storage: %w", err)
		}
		frameURLs = append(frameURLs, uploaded)
	}
	if len(frameURLs) > 0 {
		params.Set("image", strings.Join(frameURLs, "|"))
	}

	// Upload multi-image guidance references separately using reference_images (separated by |).
	if len(options.ReferenceImageURLs) > 0 {
		var refURLs []string
		for _, ref := range options.ReferenceImageURLs {
			if ref == "" {
				continue
			}
			uploaded, err := media.EnsurePublicMediaURL(c.HTTPClient, c.MediaBaseURL, c.APIKey, c.StorageDir, ref)
			if err != nil {
				return nil, fmt.Errorf("upload reference image to Pollinations media storage: %w", err)
			}
			refURLs = append(refURLs, uploaded)
		}
		if len(refURLs) > 0 {
			params.Set("reference_images", strings.Join(refURLs, "|"))
		}
	}

	encodedPrompt := url.PathEscape(prompt)
	endpoint := fmt.Sprintf("%s/video/%s?%s", c.BaseURL, encodedPrompt, params.Encode())

	req, err := http.NewRequest("GET", endpoint, nil)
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
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Pollinations returned JSON instead of video: %s", string(body))
	}

	timestamp := time.Now().Format("20060102_150405")
	uniqueID := uuid.New().String()[:8]
	filename := fmt.Sprintf("pollinations_%s_%s.mp4", timestamp, uniqueID)
	targetPath := filepath.Join(c.StorageDir, "videos", filename)

	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}

	outFile, err := os.Create(targetPath)
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	if _, err = io.Copy(outFile, resp.Body); err != nil {
		outFile.Close()
		os.Remove(targetPath)
		return nil, fmt.Errorf("save file: %w", err)
	}
	if err = outFile.Close(); err != nil {
		os.Remove(targetPath)
		return nil, fmt.Errorf("close file: %w", err)
	}

	return &VideoResult{
		Status:    "succeeded",
		VideoURL:  "videos/" + filename,
		Completed: true,
	}, nil
}

func (c *PollinationsVideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	return nil, fmt.Errorf("polling not supported for Pollinations video generation")
}
