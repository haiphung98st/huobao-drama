package video

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

// HuggingFaceVideoClient implements VideoClient for Hugging Face Inference API.
// It supports models like genmo/mochi-1-preview, etc.
type HuggingFaceVideoClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	StorageDir string
	HTTPClient *http.Client
}

type HuggingFaceRequest struct {
	Inputs string `json:"inputs"`
}

func NewHuggingFaceVideoClient(baseURL, apiKey, model, storageDir string) *HuggingFaceVideoClient {
	if baseURL == "" {
		baseURL = "https://router.huggingface.co/hf-inference/models"
	}
	return &HuggingFaceVideoClient{
		BaseURL:    baseURL,
		APIKey:     apiKey,
		Model:      model,
		StorageDir: storageDir,
		HTTPClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
	}
}

func (c *HuggingFaceVideoClient) GenerateVideo(imageURL, prompt string, opts ...VideoOption) (*VideoResult, error) {
	options := &VideoOptions{}
	for _, opt := range opts {
		opt(options)
	}

	model := c.Model
	if options.Model != "" {
		model = options.Model
	}

	if model == "" {
		model = "genmo/mochi-1-preview"
	}

	// HF Router API: POST https://router.huggingface.co/hf-inference/models/{model}
	endpoint := fmt.Sprintf("%s/%s", c.BaseURL, model)
	
	reqBody := HuggingFaceRequest{
		Inputs: prompt,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	fmt.Printf("[Hugging Face] Generating video with model %s: %s\n", model, prompt)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	// Hugging Face Inference API for video often returns the binary MP4 file
	// Save it to local storage
	timestamp := time.Now().Format("20060102_150405")
	uniqueID := uuid.New().String()[:8]
	filename := fmt.Sprintf("hf_%s_%s.mp4", timestamp, uniqueID)
	targetPath := filepath.Join(c.StorageDir, "videos", filename)

	// Ensure directory exists
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}

	out, err := os.Create(targetPath)
	if err != nil {
		return nil, fmt.Errorf("create file: %w", err)
	}

	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(targetPath)
		return nil, fmt.Errorf("save video: %w", err)
	}
	if err := out.Close(); err != nil {
		os.Remove(targetPath)
		return nil, fmt.Errorf("close video: %w", err)
	}

	// Relative path with forward slashes for web compatibility
	relativePath := "videos/" + filename

	return &VideoResult{
		Status:    "completed",
		VideoURL:  relativePath, // We store the relative path directly as VideoURL for local downloads
		Completed: true,
	}, nil
}

func (c *HuggingFaceVideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	return nil, fmt.Errorf("not supported for Hugging Face Inference API (synchronous)")
}
