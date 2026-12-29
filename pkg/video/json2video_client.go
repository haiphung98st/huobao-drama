package video

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// JSON2VideoClient implements VideoClient for JSON2Video API.
// Note: This is a video rendering API, not a generative AI in the same way as Sora/Mochi.
type JSON2VideoClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

type JSON2VideoRequest struct {
	Resolution string          `json:"resolution"`
	Quality    string          `json:"quality"`
	Scenes     []JSON2VideoScene `json:"scenes"`
}

type JSON2VideoScene struct {
	Elements []JSON2VideoElement `json:"elements"`
}

type JSON2VideoElement struct {
	Type     string `json:"type"`
	Src      string `json:"src,omitempty"`
	Text     string `json:"text,omitempty"`
	Duration int    `json:"duration,omitempty"`
	Style    string `json:"style,omitempty"`
}

type JSON2VideoResponse struct {
	Project string `json:"project"` // This is the task/project ID
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

type JSON2VideoStatusResponse struct {
	Status string `json:"status"`
	URL    string `json:"url,omitempty"`
	Error  string `json:"error,omitempty"`
}

func NewJSON2VideoClient(baseURL, apiKey, model string) *JSON2VideoClient {
	if baseURL == "" {
		baseURL = "https://api.json2video.com/v1"
	}
	return &JSON2VideoClient{
		BaseURL: baseURL,
		APIKey:  apiKey,
		Model:   model,
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *JSON2VideoClient) GenerateVideo(imageURL, prompt string, opts ...VideoOption) (*VideoResult, error) {
	options := &VideoOptions{
		Duration: 5,
	}
	for _, opt := range opts {
		opt(options)
	}

	elements := make([]JSON2VideoElement, 0, 2)
	if strings.HasPrefix(imageURL, "http://") || strings.HasPrefix(imageURL, "https://") {
		elements = append(elements, JSON2VideoElement{
			Type:     "image",
			Src:      imageURL,
			Duration: options.Duration,
		})
	}
	elements = append(elements, JSON2VideoElement{
		Type:     "text",
		Text:     prompt,
		Duration: options.Duration,
		Style:    "subtitle",
	})

	// Create a video with optional image background and prompt subtitle
	reqBody := JSON2VideoRequest{
		Resolution: "720p",
		Quality:    "high",
		Scenes: []JSON2VideoScene{
			{
				Elements: elements,
			},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := c.BaseURL + "/render"
	req, err := http.NewRequest("POST", endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.APIKey)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var result JSON2VideoResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	return &VideoResult{
		TaskID:    result.Project,
		Status:    "processing",
		Completed: false,
	}, nil
}

func (c *JSON2VideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	endpoint := fmt.Sprintf("%s/project?project=%s", c.BaseURL, url.QueryEscape(taskID))
	req, err := http.NewRequest("GET", endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("x-api-key", c.APIKey)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var result JSON2VideoStatusResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	videoResult := &VideoResult{
		TaskID:    taskID,
		Status:    result.Status,
		Completed: result.Status == "completed",
		VideoURL:  result.URL,
		Error:     result.Error,
	}

	return videoResult, nil
}
