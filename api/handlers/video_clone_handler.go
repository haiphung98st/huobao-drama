package handlers

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
)

type VideoCloneHandler struct {
	log        *logger.Logger
	storageDir string
	pythonBin  string
	scriptPath string
}

func NewVideoCloneHandler(log *logger.Logger, storageDir string) *VideoCloneHandler {
	cwd, _ := os.Getwd()
	pyBin := os.Getenv("EDGE_TTS_PYTHON")
	if pyBin == "" {
		candidate := filepath.Join(cwd, ".venv-tts", "bin", "python")
		if _, err := os.Stat(candidate); err == nil {
			pyBin = candidate
		} else {
			pyBin = "python3"
		}
	}
	return &VideoCloneHandler{
		log:        log,
		storageDir: storageDir,
		pythonBin:  pyBin,
		scriptPath: filepath.Join(cwd, "scripts", "analyze_reference_video.py"),
	}
}

// Analyze accepts either a multipart uploaded video ("file") or a form/JSON "video_url"
// pointing to an existing /static/... video, extracts scene cuts + thumbnails + mood
// locally via FFmpeg + NumPy (0 cost), and returns storyboard_cuts ready for Multi-Cut render.
// POST /api/v1/pipeline/clone-video/analyze
func (h *VideoCloneHandler) Analyze(c *gin.Context) {
	jobID := fmt.Sprintf("clone_%d", time.Now().UnixNano()/1e6)
	jobDir := filepath.Join(h.storageDir, "videos", "clone_refs", jobID)
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		response.InternalError(c, "Failed to create clone analysis directory: "+err.Error())
		return
	}

	var srcPath string
	if fh, err := c.FormFile("file"); err == nil && fh != nil {
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		if ext == "" {
			ext = ".mp4"
		}
		if ext != ".mp4" && ext != ".mov" && ext != ".webm" && ext != ".mkv" {
			response.BadRequest(c, "Unsupported video format: "+ext+" (use mp4, mov, webm, mkv)")
			return
		}
		srcPath = filepath.Join(jobDir, "reference"+ext)
		if err := c.SaveUploadedFile(fh, srcPath); err != nil {
			response.InternalError(c, "Failed to save uploaded video: "+err.Error())
			return
		}
	} else {
		var body struct {
			VideoURL string `json:"video_url"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.VideoURL) == "" {
			response.BadRequest(c, "Upload a video file or provide a /static/... video_url")
			return
		}
		raw := strings.TrimSpace(body.VideoURL)
		if idx := strings.Index(raw, "/static/"); idx >= 0 {
			rel := strings.TrimPrefix(raw[idx:], "/static/")
			srcPath = filepath.Clean(filepath.Join(h.storageDir, rel))
		} else {
			response.BadRequest(c, "video_url must point to a local /static/... video or upload a file directly")
			return
		}
		absStorage, _ := filepath.Abs(h.storageDir)
		absSrc, _ := filepath.Abs(srcPath)
		if !strings.HasPrefix(absSrc, absStorage) {
			response.BadRequest(c, "Invalid video_url path")
			return
		}
		if _, err := os.Stat(srcPath); err != nil {
			response.BadRequest(c, "Reference video not found on server")
			return
		}
	}

	urlPrefix := "/static/videos/clone_refs/" + jobID
	cmd := exec.Command(
		h.pythonBin, h.scriptPath,
		"--input", srcPath,
		"--out-dir", jobDir,
		"--url-prefix", urlPrefix,
		"--max-cuts", "6",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.log.Errorw("Clone video analyze failed", "error", err, "output", string(out))
		response.InternalError(c, "Reference video analysis failed: "+trimTail(string(out), 240))
		return
	}

	var parsed map[string]any
	if err := json.Unmarshal(out, &parsed); err != nil {
		h.log.Errorw("Clone video analyze invalid JSON", "error", err, "output", string(out))
		response.InternalError(c, "Analyzer returned invalid JSON")
		return
	}
	parsed["job_id"] = jobID
	response.Success(c, parsed)
}
