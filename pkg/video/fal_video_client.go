package video

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// FalVideoClient implements VideoClient for the fal.ai Queue API.
// Docs: https://fal.ai/docs/model-endpoints/queue
// Supports dozens of video models via a single API key (e.g. Wan 2.1, LTX-Video, Kling, Hailuo, Veo).
type FalVideoClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

type falSubmitResponse struct {
	RequestID   string `json:"request_id"`
	StatusURL   string `json:"status_url"`
	ResponseURL string `json:"response_url"`
	CancelURL   string `json:"cancel_url"`
	Status      string `json:"status"`
}

type falStatusResponse struct {
	Status      string `json:"status"` // IN_QUEUE, IN_PROGRESS, COMPLETED
	ResponseURL string `json:"response_url"`
	Error       string `json:"error"`
}

type falResultResponse struct {
	Video struct {
		URL         string `json:"url"`
		ContentType string `json:"content_type"`
		Width       int    `json:"width"`
		Height      int    `json:"height"`
	} `json:"video"`
	VideoURL string `json:"video_url"`
	Detail   string `json:"detail"`
	Error    string `json:"error"`
}

func NewFalVideoClient(baseURL, apiKey, model string) *FalVideoClient {
	if baseURL == "" {
		baseURL = "https://queue.fal.run"
	}
	return &FalVideoClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		Model:   model,
		HTTPClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

func (c *FalVideoClient) GenerateVideo(imageURL, prompt string, opts ...VideoOption) (*VideoResult, error) {
	options := &VideoOptions{}
	for _, opt := range opts {
		opt(options)
	}

	model := c.Model
	if options.Model != "" {
		model = options.Model
	}
	model = strings.TrimLeft(model, "/")
	if model == "" {
		model = "fal-ai/wan/v2.1/text-to-video"
	}

	payload := map[string]interface{}{
		"prompt": prompt,
	}
	if imageURL != "" {
		payload["image_url"] = imageURL
	}
	if options.AspectRatio != "" {
		payload["aspect_ratio"] = options.AspectRatio
	}
	if options.Duration > 0 {
		payload["duration"] = fmt.Sprintf("%d", options.Duration)
	}
	if options.Seed != 0 {
		payload["seed"] = options.Seed
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal fal request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/%s", c.BaseURL, model)
	req, err := http.NewRequest("POST", endpoint, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create fal request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Key "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send fal request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read fal response: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var submit falSubmitResponse
	if err := json.Unmarshal(body, &submit); err != nil {
		return nil, fmt.Errorf("parse fal response: %w", err)
	}
	if submit.RequestID == "" {
		return nil, fmt.Errorf("fal response missing request_id: %s", string(body))
	}

	// Persist status_url and response_url in TaskID so polling survives server restarts.
	statusURL := submit.StatusURL
	if statusURL == "" {
		statusURL = fmt.Sprintf("%s/%s/requests/%s/status", c.BaseURL, model, submit.RequestID)
	}
	responseURL := submit.ResponseURL
	if responseURL == "" {
		responseURL = fmt.Sprintf("%s/%s/requests/%s", c.BaseURL, model, submit.RequestID)
	}
	taskID := statusURL + "|" + responseURL

	return &VideoResult{
		TaskID:    taskID,
		Status:    "processing",
		Completed: false,
	}, nil
}

func (c *FalVideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	statusURL, responseURL := c.resolveTaskURLs(taskID)

	req, err := http.NewRequest("GET", statusURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create fal status request: %w", err)
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Key "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send fal status request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read fal status response: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var status falStatusResponse
	if err := json.Unmarshal(body, &status); err != nil {
		return nil, fmt.Errorf("parse fal status response: %w", err)
	}

	switch strings.ToUpper(status.Status) {
	case "COMPLETED":
		targetURL := responseURL
		if status.ResponseURL != "" {
			targetURL = status.ResponseURL
		}
		return c.fetchResult(taskID, targetURL)
	case "FAILED", "CANCELLED":
		errMsg := status.Error
		if errMsg == "" {
			errMsg = fmt.Sprintf("fal task %s", strings.ToLower(status.Status))
		}
		return &VideoResult{
			TaskID: taskID,
			Status: "failed",
			Error:  errMsg,
		}, nil
	default:
		return &VideoResult{
			TaskID:    taskID,
			Status:    "processing",
			Completed: false,
		}, nil
	}
}

func (c *FalVideoClient) fetchResult(taskID, responseURL string) (*VideoResult, error) {
	req, err := http.NewRequest("GET", responseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create fal result request: %w", err)
	}
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Key "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send fal result request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read fal result response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var result falResultResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse fal result response: %w", err)
	}

	videoURL := result.Video.URL
	if videoURL == "" {
		videoURL = result.VideoURL
	}
	if videoURL == "" {
		errMsg := result.Error
		if errMsg == "" {
			errMsg = result.Detail
		}
		if errMsg == "" {
			errMsg = "fal completed without video URL"
		}
		return &VideoResult{
			TaskID: taskID,
			Status: "failed",
			Error:  errMsg,
		}, nil
	}

	return &VideoResult{
		TaskID:    taskID,
		Status:    "succeeded",
		VideoURL:  videoURL,
		Width:     result.Video.Width,
		Height:    result.Video.Height,
		Completed: true,
	}, nil
}

func (c *FalVideoClient) resolveTaskURLs(taskID string) (string, string) {
	if parts := strings.SplitN(taskID, "|", 2); len(parts) == 2 {
		return parts[0], parts[1]
	}
	model := strings.TrimLeft(c.Model, "/")
	base := fmt.Sprintf("%s/%s/requests/%s", c.BaseURL, model, taskID)
	return base + "/status", base
}
