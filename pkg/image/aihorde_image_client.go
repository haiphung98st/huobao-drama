package image

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// AIHordeImageClient implements ImageClient for the AI Horde crowdsourced image generation API.
// API docs: https://aihorde.net/api/
// Anonymous key: 0000000000 (lowest priority, but free)
type AIHordeImageClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTPClient *http.Client
}

// AI Horde request/response types
type aiHordeGenerateRequest struct {
	Prompt string              `json:"prompt"`
	Params aiHordeImageParams  `json:"params"`
	NSFW   bool                `json:"nsfw"`
	Models []string            `json:"models,omitempty"`
}

type aiHordeImageParams struct {
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Steps         int     `json:"steps,omitempty"`
	CfgScale      float64 `json:"cfg_scale,omitempty"`
	Seed          string  `json:"seed,omitempty"`
	N             int     `json:"n"`
}

type aiHordeAsyncResponse struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

type aiHordeStatusResponse struct {
	Done        bool   `json:"done"`
	Faulted     bool   `json:"faulted"`
	WaitTime    int    `json:"wait_time"`
	QueuePos    int    `json:"queue_position"`
	Processing  int    `json:"processing"`
	Finished    int    `json:"finished"`
	Generations []struct {
		Img    string `json:"img"` // URL to the generated image
		Seed   string `json:"seed"`
		ID     string `json:"id"`
		Worker struct {
			Name string `json:"name"`
		} `json:"worker"`
	} `json:"generations"`
}

func NewAIHordeImageClient(baseURL, apiKey, model string) *AIHordeImageClient {
	if baseURL == "" {
		baseURL = "https://aihorde.net/api/v2"
	}
	if apiKey == "" {
		apiKey = "0000000000" // Anonymous key
	}
	if model == "" {
		model = "SDXL"
	}
	return &AIHordeImageClient{
		BaseURL: baseURL,
		APIKey:  apiKey,
		Model:   model,
		HTTPClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
	}
}

func (c *AIHordeImageClient) GenerateImage(prompt string, opts ...ImageOption) (*ImageResult, error) {
	options := &ImageOptions{
		Width:  1024,
		Height: 1024,
	}

	for _, opt := range opts {
		opt(options)
	}

	model := c.Model
	if options.Model != "" {
		model = options.Model
	}

	// Parse dimensions from Size string
	if options.Size != "" && options.Width == 1024 && options.Height == 1024 {
		var w, h int
		if _, err := fmt.Sscanf(options.Size, "%dx%d", &w, &h); err == nil && w > 0 && h > 0 {
			options.Width = w
			options.Height = h
		}
	}

	// Ensure dimensions are multiples of 64 (required by Stable Diffusion)
	options.Width = (options.Width / 64) * 64
	options.Height = (options.Height / 64) * 64
	if options.Width < 64 {
		options.Width = 512
	}
	if options.Height < 64 {
		options.Height = 512
	}
	// Cap dimensions to avoid rejection
	if options.Width > 1024 {
		options.Width = 1024
	}
	if options.Height > 1024 {
		options.Height = 1024
	}

	// Add negative prompt and style to the prompt string
	fullPrompt := prompt
	if options.NegativePrompt != "" {
		fullPrompt += " ### " + options.NegativePrompt
	}

	steps := 20
	if options.Steps > 0 {
		steps = options.Steps
	}
	cfgScale := 7.0
	if options.CfgScale > 0 {
		cfgScale = options.CfgScale
	}

	reqBody := aiHordeGenerateRequest{
		Prompt: fullPrompt,
		Params: aiHordeImageParams{
			Width:    options.Width,
			Height:   options.Height,
			Steps:    steps,
			CfgScale: cfgScale,
			N:        1,
		},
		NSFW:   false,
		Models: []string{model},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	// Step 1: Submit async generation request
	submitURL := c.BaseURL + "/generate/async"
	fmt.Printf("[AI Horde] Submitting generation request: %s\n", submitURL)

	req, err := http.NewRequest("POST", submitURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", c.APIKey)
	req.Header.Set("Client-Agent", "huobao-drama:1.0:github.com/chatfire-AI/huobao-drama")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return nil, fmt.Errorf("AI Horde API error (status %d): %s", resp.StatusCode, string(body))
	}

	var asyncResp aiHordeAsyncResponse
	if err := json.Unmarshal(body, &asyncResp); err != nil {
		return nil, fmt.Errorf("parse async response: %w", err)
	}

	if asyncResp.ID == "" {
		return nil, fmt.Errorf("no task ID returned from AI Horde: %s", string(body))
	}

	fmt.Printf("[AI Horde] Generation submitted, task ID: %s\n", asyncResp.ID)

	// Step 2: Poll for result
	statusURL := fmt.Sprintf("%s/generate/status/%s", c.BaseURL, asyncResp.ID)
	maxAttempts := 120 // Up to 10 minutes with 5s intervals
	pollInterval := 5 * time.Second

	for i := 0; i < maxAttempts; i++ {
		time.Sleep(pollInterval)

		statusResp, err := http.Get(statusURL)
		if err != nil {
			fmt.Printf("[AI Horde] Poll error: %v\n", err)
			continue
		}

		statusBody, _ := io.ReadAll(statusResp.Body)
		statusResp.Body.Close()

		var status aiHordeStatusResponse
		if err := json.Unmarshal(statusBody, &status); err != nil {
			fmt.Printf("[AI Horde] Parse status error: %v\n", err)
			continue
		}

		if status.Faulted {
			return nil, fmt.Errorf("AI Horde generation faulted")
		}

		if !status.Done {
			fmt.Printf("[AI Horde] Waiting... queue_pos=%d, wait_time=%ds\n", status.QueuePos, status.WaitTime)
			continue
		}

		// Generation complete
		if len(status.Generations) == 0 {
			return nil, fmt.Errorf("AI Horde returned no generations")
		}

		imageURL := status.Generations[0].Img
		fmt.Printf("[AI Horde] Generation complete! Image: %s\n", imageURL)

		// Download image to temp file
		imgResp, err := http.Get(imageURL)
		if err != nil {
			return nil, fmt.Errorf("download generated image: %w", err)
		}
		defer imgResp.Body.Close()

		tmpDir := os.TempDir()
		tmpFile, err := os.CreateTemp(tmpDir, "aihorde-*.png")
		if err != nil {
			return nil, fmt.Errorf("create temp file: %w", err)
		}
		defer tmpFile.Close()

		if _, err := io.Copy(tmpFile, imgResp.Body); err != nil {
			return nil, fmt.Errorf("save image: %w", err)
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

	return nil, fmt.Errorf("AI Horde generation timed out after %d attempts", maxAttempts)
}

func (c *AIHordeImageClient) GetTaskStatus(taskID string) (*ImageResult, error) {
	// AI Horde polling is handled internally in GenerateImage
	return nil, fmt.Errorf("use GenerateImage directly; AI Horde polling is handled internally")
}
