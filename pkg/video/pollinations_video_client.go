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
	"strings"
	"time"

	"github.com/google/uuid"
)

const defaultPollinationsMediaBaseURL = "https://media.pollinations.ai"

type PollinationsVideoClient struct {
	BaseURL      string
	MediaBaseURL string
	APIKey       string
	Model        string
	HTTPClient   *http.Client
	StorageDir   string
}

type pollinationsUploadResponse struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	ExpiresAt   string `json:"expiresAt"`
}

func NewPollinationsVideoClient(baseURL, apiKey, model, storageDir string) *PollinationsVideoClient {
	if baseURL == "" {
		baseURL = "https://gen.pollinations.ai"
	}
	return &PollinationsVideoClient{
		BaseURL:      strings.TrimRight(baseURL, "/"),
		MediaBaseURL: defaultPollinationsMediaBaseURL,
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

	// Upload frame images (single or first/last) to Pollinations Media Storage if local/base64.
	var frameURLs []string
	if options.FirstFrameURL != "" {
		uploaded, err := c.ensurePublicMediaURL(options.FirstFrameURL)
		if err != nil {
			return nil, fmt.Errorf("upload first frame to Pollinations media storage: %w", err)
		}
		frameURLs = append(frameURLs, uploaded)
		if options.LastFrameURL != "" {
			uploadedLast, err := c.ensurePublicMediaURL(options.LastFrameURL)
			if err != nil {
				return nil, fmt.Errorf("upload last frame to Pollinations media storage: %w", err)
			}
			frameURLs = append(frameURLs, uploadedLast)
		}
	} else if imageURL != "" {
		uploaded, err := c.ensurePublicMediaURL(imageURL)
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
			uploaded, err := c.ensurePublicMediaURL(ref)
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

	// Guard against JSON error payloads returned with 200 status.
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

// ensurePublicMediaURL returns a publicly reachable URL for Pollinations video models.
// Local files, localhost URLs, and base64 data URIs are uploaded to media.pollinations.ai/upload.
func (c *PollinationsVideoClient) ensurePublicMediaURL(input string) (string, error) {
	if isPublicRemoteURL(input) {
		return input, nil
	}

	data, ext, err := c.readMediaBytes(input)
	if err != nil {
		return "", err
	}

	mediaBase := strings.TrimRight(c.MediaBaseURL, "/")
	if mediaBase == "" {
		mediaBase = defaultPollinationsMediaBaseURL
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", "ref_"+uuid.New().String()[:8]+ext)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", mediaBase+"/upload", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if c.APIKey != "" && c.APIKey != "free" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("upload request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read upload response: %w", err)
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var uploaded pollinationsUploadResponse
	if err := json.Unmarshal(body, &uploaded); err != nil {
		return "", fmt.Errorf("parse upload response: %w", err)
	}
	if uploaded.URL == "" {
		return "", fmt.Errorf("upload response missing url: %s", string(body))
	}
	return uploaded.URL, nil
}

func (c *PollinationsVideoClient) readMediaBytes(input string) ([]byte, string, error) {
	if strings.HasPrefix(input, "data:") {
		parts := strings.SplitN(input, ",", 2)
		if len(parts) != 2 {
			return nil, "", fmt.Errorf("invalid data URI")
		}
		ext := ".png"
		switch {
		case strings.Contains(parts[0], "image/jpeg"), strings.Contains(parts[0], "image/jpg"):
			ext = ".jpg"
		case strings.Contains(parts[0], "image/webp"):
			ext = ".webp"
		case strings.Contains(parts[0], "video/mp4"):
			ext = ".mp4"
		}
		decoded, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			return nil, "", fmt.Errorf("decode base64 media: %w", err)
		}
		return decoded, ext, nil
	}

	if strings.HasPrefix(input, "http://") || strings.HasPrefix(input, "https://") {
		resp, err := c.HTTPClient.Get(input)
		if err != nil {
			return nil, "", fmt.Errorf("fetch local URL: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, "", fmt.Errorf("fetch local URL failed (status %d)", resp.StatusCode)
		}
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, "", err
		}
		ext := filepath.Ext(strings.SplitN(input, "?", 2)[0])
		if ext == "" {
			ext = ".png"
		}
		return data, ext, nil
	}

	localPath := strings.TrimPrefix(input, "file://")
	if !filepath.IsAbs(localPath) && c.StorageDir != "" {
		localPath = filepath.Join(c.StorageDir, localPath)
	}
	data, err := os.ReadFile(localPath)
	if err != nil {
		return nil, "", fmt.Errorf("read local media file: %w", err)
	}
	ext := filepath.Ext(localPath)
	if ext == "" {
		ext = ".png"
	}
	return data, ext, nil
}

func isPublicRemoteURL(raw string) bool {
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "", "localhost", "127.0.0.1", "::1", "0.0.0.0", "host.docker.internal":
		return false
	default:
		return true
	}
}

func (c *PollinationsVideoClient) GetTaskStatus(taskID string) (*VideoResult, error) {
	return nil, fmt.Errorf("polling not supported for Pollinations video generation")
}
