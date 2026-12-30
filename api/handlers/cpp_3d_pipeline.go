package handlers

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	services2 "github.com/drama-generator/backend/application/services"
	"github.com/drama-generator/backend/infrastructure/external/ffmpeg"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Cpp3DRequest struct {
	Title       string `json:"title" binding:"required"`
	StyleID     int    `json:"style_id" binding:"required"`
	Script      string `json:"script"`
	DurationSec int    `json:"duration_sec"` // 2..6
	Orientation string `json:"orientation"`  // 16:9 | 9:16
	Voice       string `json:"voice"`
}

// Cpp3DHandler integrates the MIT-licensed petergpt/cpp-3d-styles library (630 procedural C++20 3D styles).
type Cpp3DHandler struct {
	db          *gorm.DB
	log         *logger.Logger
	taskService *services2.TaskService
	ffmpeg      *ffmpeg.FFmpeg
	storageDir  string
	cppDir      string
	ccsDir      string
	pythonBin   string
	queryPath   string
	builderPath string
}

func NewCpp3DHandler(db *gorm.DB, log *logger.Logger, storageDir string) *Cpp3DHandler {
	cwd, _ := os.Getwd()
	cppDir := os.Getenv("CPP_3D_STYLES_DIR")
	if cppDir == "" {
		cppDir = filepath.Clean(filepath.Join(cwd, "..", "cpp-3d-styles", "code-to-video-cpp"))
	}
	ccsDir := os.Getenv("CARTOON_CAST_DIR")
	if ccsDir == "" {
		ccsDir = filepath.Clean(filepath.Join(cwd, "..", "cartoon-cast-studio"))
	}
	pyBin := os.Getenv("EDGE_TTS_PYTHON")
	if pyBin == "" {
		candidate := filepath.Join(cwd, ".venv-tts", "bin", "python")
		if _, err := os.Stat(candidate); err == nil {
			pyBin = candidate
		} else {
			pyBin = "python3"
		}
	}
	return &Cpp3DHandler{
		db:          db,
		log:         log,
		taskService: services2.NewTaskService(db, log),
		ffmpeg:      ffmpeg.NewFFmpeg(log),
		storageDir:  storageDir,
		cppDir:      cppDir,
		ccsDir:      ccsDir,
		pythonBin:   pyBin,
		queryPath:   filepath.Join(cwd, "scripts", "query_cpp_3d_styles.py"),
		builderPath: filepath.Join(cwd, "scripts", "build_cpp_3d_video.py"),
	}
}

// Status reports whether the C++ 3D Styles engine is ready on this machine.
// GET /api/v1/pipeline/cpp3d/status
func (h *Cpp3DHandler) Status(c *gin.Context) {
	_, errDB := os.Stat(filepath.Join(h.cppDir, "library", "index.sqlite"))
	_, errClang := exec.LookPath("clang++")
	_, errFF := exec.LookPath("ffmpeg")
	count := 0
	if entries, err := os.ReadDir(filepath.Join(h.cppDir, "library", "recipes")); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				count++
			}
		}
	}
	response.Success(c, gin.H{
		"ready":        errDB == nil && errClang == nil && errFF == nil,
		"styles_count": count,
		"clang_ok":     errClang == nil,
		"ffmpeg_ok":    errFF == nil,
		"license":      "MIT (petergpt/cpp-3d-styles)",
		"cpp_dir":      h.cppDir,
	})
}

// ListStyles searches/filters the 630 procedural C++ 3D styles from local index.sqlite.
// GET /api/v1/pipeline/cpp3d/styles?q=&family=&limit=120
func (h *Cpp3DHandler) ListStyles(c *gin.Context) {
	dbPath := filepath.Join(h.cppDir, "library", "index.sqlite")
	if _, err := os.Stat(dbPath); err != nil {
		response.BadRequest(c, "cpp-3d-styles catalog not found at "+dbPath)
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	family := strings.TrimSpace(c.Query("family"))
	limit := strings.TrimSpace(c.Query("limit"))
	if limit == "" {
		limit = "120"
	}
	cmd := exec.Command("python3", h.queryPath, dbPath, q, family, limit)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.log.Errorw("query_cpp_3d_styles failed", "output", string(out), "error", err)
		response.InternalError(c, "Failed to query C++ 3D styles")
		return
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(out, &payload); err != nil {
		response.InternalError(c, "Invalid styles payload")
		return
	}
	response.Success(c, payload)
}

// Still serves a style's real rendered preview frame (library/stills/<id>.webp).
// GET /api/v1/pipeline/cpp3d/still/:id
func (h *Cpp3DHandler) Still(c *gin.Context) {
	id, err := strconv.Atoi(strings.TrimSpace(c.Param("id")))
	if err != nil || id < 1 || id > 630 {
		response.BadRequest(c, "Invalid style id (1..630)")
		return
	}
	p := filepath.Join(h.cppDir, "library", "stills", fmt.Sprintf("%d.webp", id))
	if _, err := os.Stat(p); err != nil {
		response.NotFound(c, "Style preview not found")
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(p)
}

// Start compiles and renders the selected C++ 3D style on CPU with optional Vietnamese narration & caption overlay.
// POST /api/v1/pipeline/cpp3d
func (h *Cpp3DHandler) Start(c *gin.Context) {
	var req Cpp3DRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.StyleID < 1 || req.StyleID > 630 {
		response.BadRequest(c, "style_id must be between 1 and 630")
		return
	}
	if req.DurationSec < 2 || req.DurationSec > 6 {
		req.DurationSec = 4
	}
	if req.Orientation != "9:16" {
		req.Orientation = "16:9"
	}
	if strings.TrimSpace(req.Voice) == "" {
		req.Voice = "vi-VN-HoaiMyNeural"
	}
	if _, err := os.Stat(filepath.Join(h.cppDir, "library", "index.sqlite")); err != nil {
		response.BadRequest(c, "cpp-3d-styles not found at "+h.cppDir)
		return
	}

	task, err := h.taskService.CreateTask("cpp_3d_pipeline", fmt.Sprintf("cpp3d_%d_%d", req.StyleID, time.Now().Unix()))
	if err != nil {
		response.InternalError(c, "Failed to create C++ 3D task: "+err.Error())
		return
	}

	go h.run(task.ID, req)

	response.Success(c, gin.H{
		"task_id":  task.ID,
		"status":   "pending",
		"style_id": req.StyleID,
		"message":  "C++ 3D Styles render started",
	})
}

func (h *Cpp3DHandler) run(taskID string, req Cpp3DRequest) {
	jobID := fmt.Sprintf("cpp3d_%d_%d", req.StyleID, time.Now().UnixNano()/1e6)
	workDir := filepath.Join(os.TempDir(), "cpp3d_jobs", jobID)
	_ = os.MkdirAll(workDir, 0o755)
	defer func() { _ = os.RemoveAll(workDir) }()

	mergedDir := filepath.Join(h.storageDir, "videos", "merged")
	_ = os.MkdirAll(mergedDir, 0o755)
	outFile := fmt.Sprintf("%s.mp4", jobID)
	outPath := filepath.Join(mergedDir, outFile)
	fontsDir := filepath.Join(h.storageDir, "fonts")

	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 25, fmt.Sprintf("Extracting & compiling C++20 style #%d with Apple clang++...", req.StyleID))
	cmd := exec.Command(
		h.pythonBin, h.builderPath,
		"--cpp-dir", h.cppDir,
		"--work-dir", workDir,
		"--out-mp4", outPath,
		"--fonts-dir", fontsDir,
		"--ccs-dir", h.ccsDir,
		"--style-id", strconv.Itoa(req.StyleID),
		"--duration-sec", strconv.Itoa(req.DurationSec),
		"--orientation", req.Orientation,
		"--script", req.Script,
		"--voice", req.Voice,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.log.Errorw("C++ 3D pipeline failed", "style_id", req.StyleID, "output", string(out), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("C++ 3D render failed: %v (%s)", err, trimTail(string(out), 350)))
		return
	}

	meta := map[string]interface{}{}
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(ln, "[cpp3d] RESULT ") {
			_ = json.Unmarshal([]byte(strings.TrimPrefix(ln, "[cpp3d] RESULT ")), &meta)
		}
	}

	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 92, "Checking audio waveform...")
	report, _ := h.ffmpeg.CheckAudioWaveform(outPath)

	_ = h.taskService.UpdateTaskResult(taskID, gin.H{
		"mode":               "cpp_3d",
		"title":              req.Title,
		"script":             req.Script,
		"style_id":           req.StyleID,
		"style_name":         meta["style_name"],
		"resolution":         meta["resolution"],
		"total_duration_sec": meta["duration_sec"],
		"shot_count":         1,
		"frame_count":        meta["frame_count"],
		"tts_engine":         meta["tts_engine"],
		"ambient_sfx":        meta["ambient_sfx"],
		"video_url":          "/static/videos/merged/" + outFile,
		"waveform_report":    report,
		"license":            "MIT (petergpt/cpp-3d-styles)",
	})
	h.log.Infow("C++ 3D style video rendered", "job_id", jobID, "style_id", req.StyleID, "video", outFile)
}
