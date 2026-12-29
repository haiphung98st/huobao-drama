package tts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// TTSClient generates spoken audio from text for character dialogue or narration.
type TTSClient interface {
	Synthesize(text string, opts ...Option) (string, error)
}

// Options configures a single TTS synthesis call.
type Options struct {
	Voice  string
	Model  string
	Speed  float64
	Format string // mp3, wav, opus, aac
}

type Option func(*Options)

func WithVoice(voice string) Option {
	return func(o *Options) { o.Voice = voice }
}

func WithModel(model string) Option {
	return func(o *Options) { o.Model = model }
}

func WithSpeed(speed float64) Option {
	return func(o *Options) { o.Speed = speed }
}

func WithFormat(format string) Option {
	return func(o *Options) { o.Format = format }
}

// OpenAITTSClient calls any OpenAI-compatible POST /audio/speech endpoint
// (OpenAI, LiteLLM, Kokoro-FastAPI, vLLM audio servers, etc.).
type OpenAITTSClient struct {
	BaseURL    string
	APIKey     string
	Model      string
	Voice      string
	OutputDir  string
	HTTPClient *http.Client
}

func NewOpenAITTSClient(baseURL, apiKey, model, voice, outputDir string) *OpenAITTSClient {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if model == "" {
		model = "tts-1"
	}
	if voice == "" {
		voice = "alloy"
	}
	if outputDir == "" {
		outputDir = os.TempDir()
	}
	return &OpenAITTSClient{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		APIKey:    apiKey,
		Model:     model,
		Voice:     voice,
		OutputDir: outputDir,
		HTTPClient: &http.Client{
			Timeout: 2 * time.Minute,
		},
	}
}

func (c *OpenAITTSClient) Synthesize(text string, opts ...Option) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("tts text cannot be empty")
	}

	options := &Options{
		Voice:  c.Voice,
		Model:  c.Model,
		Speed:  1.0,
		Format: "mp3",
	}
	for _, opt := range opts {
		opt(options)
	}
	if options.Voice == "" {
		options.Voice = "alloy"
	}
	if options.Model == "" {
		options.Model = "tts-1"
	}
	if options.Format == "" {
		options.Format = "mp3"
	}
	if options.Speed <= 0 {
		options.Speed = 1.0
	}

	payload := map[string]interface{}{
		"model":           options.Model,
		"input":           text,
		"voice":           options.Voice,
		"response_format": options.Format,
		"speed":           options.Speed,
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal tts request: %w", err)
	}

	endpoint := c.BaseURL + "/audio/speech"
	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", fmt.Errorf("create tts request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send tts request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("TTS API error (status %d): %s", resp.StatusCode, string(errBody))
	}

	if err := os.MkdirAll(c.OutputDir, 0755); err != nil {
		return "", fmt.Errorf("create tts output dir: %w", err)
	}
	outPath := filepath.Join(c.OutputDir, fmt.Sprintf("tts_%d.%s", time.Now().UnixNano(), options.Format))
	outFile, err := os.Create(outPath)
	if err != nil {
		return "", fmt.Errorf("create tts file: %w", err)
	}
	defer outFile.Close()

	if _, err := io.Copy(outFile, resp.Body); err != nil {
		return "", fmt.Errorf("write tts audio: %w", err)
	}
	return outPath, nil
}
