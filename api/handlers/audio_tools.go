package handlers

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	models "github.com/drama-generator/backend/domain/models"
	"github.com/drama-generator/backend/infrastructure/external/ffmpeg"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/tts"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AudioToolsHandler provides post-production helpers: SRT export, last-frame continuity,
// BGM mixing with ducking, and OpenAI-compatible TTS synthesis.
type AudioToolsHandler struct {
	db      *gorm.DB
	log     *logger.Logger
	ffmpeg  *ffmpeg.FFmpeg
	dataDir string
}

func NewAudioToolsHandler(db *gorm.DB, log *logger.Logger, dataDir string) *AudioToolsHandler {
	return &AudioToolsHandler{
		db:      db,
		log:     log,
		ffmpeg:  ffmpeg.NewFFmpeg(log),
		dataDir: dataDir,
	}
}

// resolveLocalPath prevents escaping the configured storage directory when resolving relative paths.
func (h *AudioToolsHandler) resolveLocalPath(raw string) (string, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", fmt.Errorf("path is required")
	}
	if strings.HasPrefix(cleaned, "/static/") {
		cleaned = strings.TrimPrefix(cleaned, "/static/")
	}
	if filepath.IsAbs(cleaned) {
		return cleaned, nil
	}
	absBase, err := filepath.Abs(h.dataDir)
	if err != nil {
		return "", err
	}
	absTarget, err := filepath.Abs(filepath.Join(absBase, cleaned))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absTarget, absBase+string(os.PathSeparator)) && absTarget != absBase {
		return "", fmt.Errorf("path escapes storage directory")
	}
	return absTarget, nil
}

// ExportEpisodeSRT builds and saves an .srt subtitle file from episode storyboards.
// GET /api/v1/audio/subtitle/episode/:episode_id[?format=srt]
func (h *AudioToolsHandler) ExportEpisodeSRT(c *gin.Context) {
	epID, err := strconv.ParseUint(c.Param("episode_id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid episode ID"})
		return
	}

	var storyboards []models.Storyboard
	if err := h.db.Where("episode_id = ?", uint(epID)).Order("storyboard_number ASC").Find(&storyboards).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var entries []ffmpeg.SubtitleEntry
	cursor := 0.0
	for _, sb := range storyboards {
		dur := float64(sb.Duration)
		if dur <= 0 {
			dur = 5.0
		}
		if sb.Dialogue != nil && strings.TrimSpace(*sb.Dialogue) != "" {
			entries = append(entries, ffmpeg.SubtitleEntry{
				StartSec: cursor,
				EndSec:   cursor + dur,
				Text:     *sb.Dialogue,
			})
		}
		cursor += dur
	}

	srtContent := ffmpeg.BuildSRT(entries)
	subDir := filepath.Join(h.dataDir, "subtitles")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create subtitles directory"})
		return
	}
	relPath := filepath.Join("subtitles", fmt.Sprintf("episode_%d.srt", epID))
	fullPath := filepath.Join(h.dataDir, relPath)
	if err := os.WriteFile(fullPath, []byte(srtContent), 0644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to write subtitle file"})
		return
	}

	if c.Query("format") == "srt" {
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="episode_%d.srt"`, epID))
		c.Data(http.StatusOK, "application/x-subrip; charset=utf-8", []byte(srtContent))
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"episode_id":   epID,
		"cue_count":    len(entries),
		"subtitle_url": "/static/" + filepath.ToSlash(relPath),
		"local_path":   filepath.ToSlash(relPath),
		"content":      srtContent,
	})
}

type ExtractLastFrameRequest struct {
	VideoPath string `json:"video_path" binding:"required"`
}

// ExtractLastFrame saves the final frame of a clip for seamless next-shot chaining.
// POST /api/v1/audio/extract-last-frame
func (h *AudioToolsHandler) ExtractLastFrame(c *gin.Context) {
	var req ExtractLastFrameRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	srcPath, err := h.resolveLocalPath(req.VideoPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	relPath := filepath.Join("frames", fmt.Sprintf("last_%d.jpg", time.Now().UnixNano()))
	outPath := filepath.Join(h.dataDir, relPath)
	if _, err := h.ffmpeg.ExtractLastFrame(srcPath, outPath); err != nil {
		h.log.Errorw("Failed to extract last frame", "error", err, "video_path", srcPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"frame_url":  "/static/" + filepath.ToSlash(relPath),
		"local_path": filepath.ToSlash(relPath),
	})
}

type MixBGMRequest struct {
	VideoPath string  `json:"video_path" binding:"required"`
	BGMPath   string  `json:"bgm_path" binding:"required"`
	Volume    float64 `json:"volume"`
}

// MixBGM layers a looping BGM track with sidechain ducking onto a merged video.
// POST /api/v1/audio/mix-bgm
func (h *AudioToolsHandler) MixBGM(c *gin.Context) {
	var req MixBGMRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	videoPath, err := h.resolveLocalPath(req.VideoPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	bgmPath, err := h.resolveLocalPath(req.BGMPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	relPath := filepath.Join("videos", "merged", fmt.Sprintf("bgm_%d.mp4", time.Now().UnixNano()))
	outPath := filepath.Join(h.dataDir, relPath)
	if _, err := h.ffmpeg.MixBackgroundMusic(videoPath, bgmPath, outPath, req.Volume); err != nil {
		h.log.Errorw("Failed to mix BGM", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"video_url":  "/static/" + filepath.ToSlash(relPath),
		"local_path": filepath.ToSlash(relPath),
	})
}

type CheckWaveformRequest struct {
	VideoPath string `json:"video_path" binding:"required"`
}

// CheckWaveform inspects an exported MP4's audio stream for dropouts and loudness.
// POST /api/v1/audio/check-waveform
func (h *AudioToolsHandler) CheckWaveform(c *gin.Context) {
	var req CheckWaveformRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	videoPath, err := h.resolveLocalPath(req.VideoPath)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	report, err := h.ffmpeg.CheckAudioWaveform(videoPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, report)
}

type SynthesizeTTSRequest struct {
	Text    string  `json:"text" binding:"required"`
	Voice   string  `json:"voice"`
	Model   string  `json:"model"`
	Speed   float64 `json:"speed"`
	Format  string  `json:"format"`
	BaseURL string  `json:"base_url"`
}

// SynthesizeTTS generates spoken dialogue audio via an OpenAI-compatible /audio/speech config.
// Looks up active `audio` / `tts` AI configs first, then falls back to active `openai` text configs.
// POST /api/v1/audio/tts
func (h *AudioToolsHandler) SynthesizeTTS(c *gin.Context) {
	var req SynthesizeTTSRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	var cfg models.AIServiceConfig
	found := h.db.Where("service_type IN ? AND is_active = ?", []string{"audio", "tts"}, true).
		Order("is_default DESC, priority DESC").First(&cfg).Error == nil
	if !found {
		found = h.db.Where("provider = ? AND is_active = ?", "openai", true).
			Order("is_default DESC, priority DESC").First(&cfg).Error == nil
	}
	if !found && req.BaseURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No active TTS/audio or OpenAI AI configuration found"})
		return
	}

	baseURL := cfg.BaseURL
	if req.BaseURL != "" {
		baseURL = req.BaseURL
	}
	model := req.Model
	if model == "" {
		if len(cfg.Model) > 0 && (cfg.ServiceType == "audio" || cfg.ServiceType == "tts") {
			model = cfg.Model[0]
		} else {
			model = "tts-1"
		}
	}

	outDir := filepath.Join(h.dataDir, "audios")
	client := tts.NewOpenAITTSClient(baseURL, cfg.APIKey, model, req.Voice, outDir)
	outPath, err := client.Synthesize(
		req.Text,
		tts.WithVoice(req.Voice),
		tts.WithModel(model),
		tts.WithSpeed(req.Speed),
		tts.WithFormat(req.Format),
	)
	if err != nil {
		h.log.Errorw("TTS synthesis failed", "error", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}

	duration, _ := h.ffmpeg.GetVideoDuration(outPath)
	relPath := filepath.Join("audios", filepath.Base(outPath))
	c.JSON(http.StatusOK, gin.H{
		"audio_url":  "/static/" + filepath.ToSlash(relPath),
		"local_path": filepath.ToSlash(relPath),
		"duration":   duration,
	})
}
