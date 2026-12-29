package video

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ComfyUIVideoClient implements VideoClient for a self-hosted or remote ComfyUI instance
// (local GPU, Docker via http://host.docker.internal:8188, Google Colab, or RunPod).
//
// Custom workflow JSON can be provided via Settings (or WorkflowTemplate) using placeholders:
// {{PROMPT}}, {{IMAGE}}, {{SEED}}, {{WIDTH}}, {{HEIGHT}}, {{DURATION}}.
type ComfyUIVideoClient struct {
	BaseURL          string
	APIKey           string
	Model            string
	StorageDir       string
	WorkflowTemplate string
	HTTPClient       *http.Client
}

type comfyUIPromptResponse struct {
	PromptID string `json:"prompt_id"`
	Number   int    `json:"number"`
	Error    struct {
		Message string `json:"message"`
	} `json:"error"`
}

type comfyUIUploadResponse struct {
	Name      string `json:"name"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
}

type comfyUIMediaItem struct {
	Filename  string `json:"filename"`
	Subfolder string `json:"subfolder"`
	Type      string `json:"type"`
}

type comfyUIHistoryEntry struct {
	Status struct {
		StatusStr string `json:"status_str"`
		Completed bool   `json:"completed"`
	} `json:"status"`
	Outputs map[string]struct {
		Videos []comfyUIMediaItem `json:"videos"`
		Gifs   []comfyUIMediaItem `json:"gifs"`
		Images []comfyUIMediaItem `json:"images"`
	} `json:"outputs"`
}

func NewComfyUIVideoClient(baseURL, apiKey, model, storageDir, workflowTemplate string) *ComfyUIVideoClient {
	if baseURL == "" {
		baseURL = "http://localhost:8188"
	}
	return &ComfyUIVideoClient{
		BaseURL:          strings.TrimRight(baseURL, "/"),
		APIKey:           apiKey,
		Model:            model,
		StorageDir:       storageDir,
		WorkflowTemplate: workflowTemplate,
		HTTPClient: &http.Client{
			Timeout: 2 * time.Minute,
		},
	}
}

func (c *ComfyUIVideoClient) GenerateVideo(imageURL, prompt string, opts ...VideoOption) (*VideoResult, error) {
	options := &VideoOptions{
		Duration: 5,
		Seed:     time.Now().UnixNano() % 2147483647,
	}
	for _, opt := range opts {
		opt(options)
	}

	if strings.TrimSpace(c.WorkflowTemplate) == "" {
		return nil, fmt.Errorf("API error (status 400): ComfyUI requires a workflow JSON template in config Settings (placeholders: {{PROMPT}}, {{IMAGE}}, {{SEED}}, {{WIDTH}}, {{HEIGHT}}, {{DURATION}})")
	}

	uploadedImage := ""
	if imageURL != "" {
		name, err := c.uploadImage(imageURL)
		if err != nil {
			return nil, fmt.Errorf("upload image to ComfyUI: %w", err)
		}
		uploadedImage = name
	}

	width, height := 832, 480
	if options.AspectRatio == "9:16" {
		width, height = 480, 832
	} else if options.AspectRatio == "1:1" {
		width, height = 640, 640
	}

	escapedPrompt, _ := json.Marshal(prompt)
	escapedImage, _ := json.Marshal(uploadedImage)

	workflowStr := c.WorkflowTemplate
	// Replace quoted placeholders cleanly first, then bare placeholders.
	workflowStr = strings.ReplaceAll(workflowStr, `"{{PROMPT}}"`, string(escapedPrompt))
	workflowStr = strings.ReplaceAll(workflowStr, "{{PROMPT}}", strings.Trim(string(escapedPrompt), `"`))
	workflowStr = strings.ReplaceAll(workflowStr, `"{{IMAGE}}"`, string(escapedImage))
	workflowStr = strings.ReplaceAll(workflowStr, "{{IMAGE}}", uploadedImage)
	workflowStr = strings.ReplaceAll(workflowStr, "{{SEED}}", strconv.FormatInt(options.Seed, 10))
	workflowStr = strings.ReplaceAll(workflowStr, "{{WIDTH}}", strconv.Itoa(width))
	workflowStr = strings.ReplaceAll(workflowStr, "{{HEIGHT}}", strconv.Itoa(height))
	workflowStr = strings.ReplaceAll(workflowStr, "{{DURATION}}", strconv.Itoa(options.Duration))

	var workflowObj interface{}
	if err := json.Unmarshal([]byte(workflowStr), &workflowObj); err != nil {
		return nil, fmt.Errorf("API error (status 400): invalid ComfyUI workflow JSON: %w", err)
	}

	reqBody := map[string]interface{}{
		"prompt":    workflowObj,
		"client_id": "huobao-drama",
	}
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal ComfyUI prompt: %w", err)
	}

	req, err := http.NewRequest("POST", c.BaseURL+"/prompt", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create ComfyUI request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" && c.APIKey != "free" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send ComfyUI request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read ComfyUI response: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var result comfyUIPromptResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse ComfyUI response: %w", err)
	}
	if result.PromptID == "" {
		msg := result.Error.Message
		if msg == "" {
			msg = string(body)
		}
		return nil, fmt.Errorf("ComfyUI error: %s", msg)
	}

	return &VideoResult{
		TaskID:    result.PromptID,
		Status:    "processing",
		Completed: false,
	}, nil
}

func (c *ComfyUIVideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	endpoint := fmt.Sprintf("%s/history/%s", c.BaseURL, url.PathEscape(taskID))
	req, err := http.NewRequest("GET", endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("create ComfyUI history request: %w", err)
	}
	if c.APIKey != "" && c.APIKey != "free" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("send ComfyUI history request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read ComfyUI history response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var history map[string]comfyUIHistoryEntry
	if err := json.Unmarshal(body, &history); err != nil {
		return nil, fmt.Errorf("parse ComfyUI history response: %w", err)
	}

	entry, ok := history[taskID]
	if !ok {
		return &VideoResult{
			TaskID:    taskID,
			Status:    "processing",
			Completed: false,
		}, nil
	}

	if strings.EqualFold(entry.Status.StatusStr, "error") {
		return &VideoResult{
			TaskID: taskID,
			Status: "failed",
			Error:  "ComfyUI execution failed",
		}, nil
	}

	for _, output := range entry.Outputs {
		candidates := make([]comfyUIMediaItem, 0, len(output.Videos)+len(output.Gifs)+len(output.Images))
		candidates = append(candidates, output.Videos...)
		candidates = append(candidates, output.Gifs...)
		for _, img := range output.Images {
			ext := strings.ToLower(filepath.Ext(img.Filename))
			if ext == ".mp4" || ext == ".webm" || ext == ".mov" || ext == ".gif" {
				candidates = append(candidates, img)
			}
		}

		if len(candidates) > 0 {
			item := candidates[0]
			relPath, err := c.downloadOutput(item)
			if err != nil {
				return nil, fmt.Errorf("download ComfyUI output: %w", err)
			}
			return &VideoResult{
				TaskID:    taskID,
				Status:    "succeeded",
				VideoURL:  relPath,
				Completed: true,
			}, nil
		}
	}

	return &VideoResult{
		TaskID:    taskID,
		Status:    "processing",
		Completed: false,
	}, nil
}

func (c *ComfyUIVideoClient) uploadImage(imageURL string) (string, error) {
	var data []byte
	ext := ".png"

	if strings.HasPrefix(imageURL, "data:") {
		parts := strings.SplitN(imageURL, ",", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid data URI")
		}
		if strings.Contains(parts[0], "image/jpeg") || strings.Contains(parts[0], "image/jpg") {
			ext = ".jpg"
		} else if strings.Contains(parts[0], "image/webp") {
			ext = ".webp"
		}
		decoded, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return "", fmt.Errorf("decode base64 image: %w", err)
		}
		data = decoded
	} else if strings.HasPrefix(imageURL, "http://") || strings.HasPrefix(imageURL, "https://") {
		resp, err := c.HTTPClient.Get(imageURL)
		if err != nil {
			return "", fmt.Errorf("fetch image URL: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("fetch image URL failed (status %d)", resp.StatusCode)
		}
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", fmt.Errorf("read image URL: %w", err)
		}
		data = b
	} else {
		return "", fmt.Errorf("unsupported image format for ComfyUI upload")
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("image", "huobao_"+uuid.New().String()[:8]+ext)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := writer.WriteField("overwrite", "true"); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", c.BaseURL+"/upload/image", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if c.APIKey != "" && c.APIKey != "free" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var upload comfyUIUploadResponse
	if err := json.Unmarshal(body, &upload); err != nil {
		return "", fmt.Errorf("parse ComfyUI upload response: %w", err)
	}
	return upload.Name, nil
}

func (c *ComfyUIVideoClient) downloadOutput(item comfyUIMediaItem) (string, error) {
	itemType := item.Type
	if itemType == "" {
		itemType = "output"
	}
	q := url.Values{}
	q.Set("filename", item.Filename)
	q.Set("subfolder", item.Subfolder)
	q.Set("type", itemType)

	req, err := http.NewRequest("GET", c.BaseURL+"/view?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	if c.APIKey != "" && c.APIKey != "free" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	ext := filepath.Ext(item.Filename)
	if ext == "" {
		ext = ".mp4"
	}
	filename := fmt.Sprintf("comfyui_%s_%s%s", time.Now().Format("20060102_150405"), uuid.New().String()[:8], ext)
	targetPath := filepath.Join(c.StorageDir, "videos", filename)
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return "", err
	}

	out, err := os.Create(targetPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		os.Remove(targetPath)
		return "", err
	}
	if err := out.Close(); err != nil {
		os.Remove(targetPath)
		return "", err
	}

	return "videos/" + filename, nil
}
