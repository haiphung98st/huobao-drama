package media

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

	"github.com/google/uuid"
)

// DefaultPollinationsMediaBaseURL is the dedicated Media Storage origin declared in Pollinations OpenAPI 0.3.0.
const DefaultPollinationsMediaBaseURL = "https://media.pollinations.ai"

type uploadResponse struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	ExpiresAt   string `json:"expiresAt"`
}

// EnsurePublicMediaURL returns a publicly reachable HTTP(S) URL for Pollinations image/video models.
// Local files, localhost URLs, and base64 data URIs are uploaded to POST {mediaBaseURL}/upload.
func EnsurePublicMediaURL(client *http.Client, mediaBaseURL, apiKey, storageDir, input string) (string, error) {
	if IsPublicRemoteURL(input) {
		return input, nil
	}

	if client == nil {
		client = http.DefaultClient
	}

	data, ext, err := readMediaBytes(client, storageDir, input)
	if err != nil {
		return "", err
	}

	base := strings.TrimRight(mediaBaseURL, "/")
	if base == "" {
		base = DefaultPollinationsMediaBaseURL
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

	req, err := http.NewRequest("POST", base+"/upload", &buf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if apiKey != "" && apiKey != "free" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := client.Do(req)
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

	var uploaded uploadResponse
	if err := json.Unmarshal(body, &uploaded); err != nil {
		return "", fmt.Errorf("parse upload response: %w", err)
	}
	if uploaded.URL == "" {
		return "", fmt.Errorf("upload response missing url: %s", string(body))
	}
	return uploaded.URL, nil
}

// IsPublicRemoteURL reports whether raw is an HTTP(S) URL not pointing to localhost/loopback.
func IsPublicRemoteURL(raw string) bool {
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

func readMediaBytes(client *http.Client, storageDir, input string) ([]byte, string, error) {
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
		resp, err := client.Get(input)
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
	if !filepath.IsAbs(localPath) && storageDir != "" {
		localPath = filepath.Join(storageDir, localPath)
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
