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

	"github.com/google/uuid"
)

type PollinationsVideoClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
	StorageDir string
}

func NewPollinationsVideoClient(baseURL, apiKey, model, storageDir string) *PollinationsVideoClient {
	if baseURL == "" {
		baseURL = "https://gen.pollinations.ai"
	}
	return &PollinationsVideoClient{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		Model:      model,
		StorageDir: storageDir,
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

	// Construct the URL: https://gen.pollinations.ai/video/{prompt}?model={model}
	encodedPrompt := url.PathEscape(prompt)
	endpoint := fmt.Sprintf("%s/video/%s?model=%s", c.BaseURL, encodedPrompt, model)
	if strings.HasPrefix(imageURL, "http://") || strings.HasPrefix(imageURL, "https://") {
		endpoint = fmt.Sprintf("%s&image=%s", endpoint, url.QueryEscape(imageURL))
	}

	if options.Seed != 0 {
		endpoint = fmt.Sprintf("%s&seed=%d", endpoint, options.Seed)
	}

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

	// Generate a unique filename using timestamp and UUID
	timestamp := time.Now().Format("20060102_150405")
	uniqueID := uuid.New().String()[:8]
	filename := fmt.Sprintf("pollinations_%s_%s.mp4", timestamp, uniqueID)
	targetPath := filepath.Join(c.StorageDir, "videos", filename)

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}

	// Save the video file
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

	// Return the relative path as VideoURL with forward slashes for web compatibility
	return &VideoResult{
		Status:    "succeeded",
		VideoURL:  "videos/" + filename,
		Completed: true,
	}, nil
}

func (c *PollinationsVideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	// Pollinations video generation (GET /video/{prompt}) is synchronous and returns the file directly.
	// So we don't need task polling if we download it immediately in GenerateVideo.
	return nil, fmt.Errorf("polling not supported for Pollinations video generation")
}
