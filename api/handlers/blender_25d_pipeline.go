package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	services2 "github.com/drama-generator/backend/application/services"
	"github.com/drama-generator/backend/infrastructure/external/ffmpeg"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Blender25DHandler integrates the real 3D Blender 2.5D pipeline
// with Vietnamese TTS voiceover, CC0 ambient bed, Be Vietnam Pro captions,
// and dual render modes (fast Ken Burns preview vs full 15->30fps 3D animation).
type Blender25DHandler struct {
	db          *gorm.DB
	log         *logger.Logger
	taskService *services2.TaskService
	ffmpeg      *ffmpeg.FFmpeg
	storageDir  string
	scriptsDir  string
	ccsDir      string
	pythonBin   string
	builderPath string
}

func NewBlender25DHandler(db *gorm.DB, log *logger.Logger, storageDir string) *Blender25DHandler {
	cwd, _ := os.Getwd()
	scriptsDir := os.Getenv("BLENDER_25D_DIR")
	if scriptsDir == "" {
		perm := filepath.Clean(filepath.Join(cwd, "..", "blender-25d-scripts"))
		if _, err := os.Stat(filepath.Join(perm, "blender", "build_scene.py")); err == nil {
			scriptsDir = perm
		} else {
			scriptsDir = "/tmp/hoat-hinh-2.5d-blender/2.5D_scripts"
		}
	}
	ccsDir := os.Getenv("CARTOON_CAST_DIR")
	if ccsDir == "" {
		ccsDir = filepath.Clean(filepath.Join(cwd, "..", "cartoon-cast-studio"))
	}
	pyBin := findVenvPython(cwd)
	return &Blender25DHandler{
		db:          db,
		log:         log,
		taskService: services2.NewTaskService(db, log),
		ffmpeg:      ffmpeg.NewFFmpeg(log),
		storageDir:  storageDir,
		scriptsDir:  scriptsDir,
		ccsDir:      ccsDir,
		pythonBin:   pyBin,
		builderPath: filepath.Join(cwd, "scripts", "build_blender_25d_video.py"),
	}
}

func findBlenderBinary() string {
	if p, err := exec.LookPath("blender"); err == nil {
		return p
	}
	candidates := []string{
		"/Applications/Blender.app/Contents/MacOS/Blender",
		"/opt/homebrew/bin/blender",
		`C:\Program Files\Blender Foundation\Blender 5.3\blender.exe`,
		`C:\Program Files\Blender Foundation\Blender 4.3\blender.exe`,
		`C:\Program Files\Blender Foundation\Blender 4.2\blender.exe`,
		`C:\Program Files\Blender Foundation\Blender 4.1\blender.exe`,
		`C:\Program Files\Blender Foundation\Blender 4.0\blender.exe`,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

// Status reports whether Blender 2.5D can run on this machine right now.
// GET /api/v1/pipeline/blender25d/status
func (h *Blender25DHandler) Status(c *gin.Context) {
	bin := findBlenderBinary()
	scriptsOK := false
	if _, err := os.Stat(filepath.Join(h.scriptsDir, "blender", "build_scene.py")); err == nil {
		scriptsOK = true
	}
	response.Success(c, gin.H{
		"blender_installed": bin != "",
		"blender_path":      bin,
		"scripts_found":     scriptsOK,
		"scripts_dir":       h.scriptsDir,
		"install_hint":      "brew install --cask blender (recommended: free ~5 GB disk space first)",
		"ready":             bin != "" && scriptsOK,
	})
}

type Blender25DRequest struct {
	Title        string `json:"title" binding:"required"`
	Script       string `json:"script" binding:"required,min=10"`
	RenderMode   string `json:"render_mode"` // preview | full
	Resolution   string `json:"resolution"`  // 540x960 | 1080x1920
	Voice        string `json:"voice"`
	RenderStills bool   `json:"render_stills"`
}

// Start runs the real Blender 2.5D pipeline end-to-end with Vietnamese TTS, captions, and audio waveform verification.
// POST /api/v1/pipeline/blender25d
func (h *Blender25DHandler) Start(c *gin.Context) {
	var req Blender25DRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.RenderMode != "full" {
		req.RenderMode = "preview"
	}
	if req.Resolution != "1080x1920" {
		req.Resolution = "540x960"
	}
	if strings.TrimSpace(req.Voice) == "" {
		req.Voice = "vi-VN-HoaiMyNeural"
	}
	bin := findBlenderBinary()
	if bin == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"error": gin.H{
				"code":    "BLENDER_NOT_INSTALLED",
				"message": "Blender is not installed on this Mac yet. Free ~5 GB disk space and run: brew install --cask blender — or use Remotion 2.5D Parallax (instant, 0 extra disk space).",
			},
		})
		return
	}
	if _, err := os.Stat(filepath.Join(h.scriptsDir, "blender", "build_scene.py")); err != nil {
		response.BadRequest(c, "Blender 2.5D scripts not found at "+h.scriptsDir)
		return
	}

	task, err := h.taskService.CreateTask("blender_25d_pipeline", fmt.Sprintf("b25d_%d", time.Now().Unix()))
	if err != nil {
		response.InternalError(c, "Failed to create Blender task: "+err.Error())
		return
	}

	go h.run(task.ID, bin, req)

	response.Success(c, gin.H{
		"task_id":     task.ID,
		"status":      "pending",
		"render_mode": req.RenderMode,
		"resolution":  req.Resolution,
		"message":     "Blender 2.5D render started",
	})
}

func (h *Blender25DHandler) run(taskID, blenderBin string, req Blender25DRequest) {
	jobID := fmt.Sprintf("b25d_%d", time.Now().UnixNano()/1e6)
	workDir := filepath.Join(os.TempDir(), "b25d_jobs", jobID)
	_ = os.MkdirAll(workDir, 0o755)
	defer func() { _ = os.RemoveAll(workDir) }()

	mergedDir := filepath.Join(h.storageDir, "videos", "merged")
	subDir := filepath.Join(h.storageDir, "subtitles")
	_ = os.MkdirAll(mergedDir, 0o755)
	_ = os.MkdirAll(subDir, 0o755)
	outFile := fmt.Sprintf("blender25d_%s_%s.mp4", req.RenderMode, jobID)
	outPath := filepath.Join(mergedDir, outFile)
	subFile := fmt.Sprintf("blender25d_%s.srt", jobID)
	subPath := filepath.Join(subDir, subFile)
	fontsDir := filepath.Join(h.storageDir, "fonts")

	msg := "Synthesizing Vietnamese voiceover & building 3D Blender scene..."
	if req.RenderMode == "full" {
		msg = "Synthesizing voiceover & rendering full 3D Blender 2.5D animation (15→30fps)..."
	}
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 25, msg)

	cmd := exec.Command(
		h.pythonBin, h.builderPath,
		"--work-dir", workDir,
		"--scripts-dir", h.scriptsDir,
		"--blender-bin", blenderBin,
		"--out-mp4", outPath,
		"--sub-out", subPath,
		"--fonts-dir", fontsDir,
		"--ccs-dir", h.ccsDir,
		"--title", req.Title,
		"--script", req.Script,
		"--mode", req.RenderMode,
		"--resolution", req.Resolution,
		"--voice", req.Voice,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.log.Errorw("Blender 2.5D pipeline failed", "output", string(out), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("Blender 2.5D failed: %v (%s)", err, trimTail(string(out), 350)))
		return
	}

	meta := map[string]interface{}{}
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(ln, "[b25d] RESULT ") {
			raw := strings.TrimPrefix(ln, "[b25d] RESULT ")
			_ = json.Unmarshal([]byte(raw), &meta)
		}
	}

	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 94, "Checking audio waveform coverage...")
	report, werr := h.ffmpeg.CheckAudioWaveform(outPath)
	var warnings []string
	if werr != nil {
		warnings = append(warnings, "Waveform check skipped: "+werr.Error())
	} else if !report.Healthy {
		warnings = append(warnings, "Waveform reported low coverage or trailing drop.")
	}

	_ = h.taskService.UpdateTaskResult(taskID, gin.H{
		"mode":               "blender_25d",
		"render_mode":        req.RenderMode,
		"title":              req.Title,
		"script":             req.Script,
		"video_url":          "/static/videos/merged/" + outFile,
		"subtitle_url":       "/static/subtitles/" + subFile,
		"resolution":         meta["resolution"],
		"total_duration_sec": meta["duration_sec"],
		"shot_count":         meta["shot_count"],
		"frame_count":        meta["frame_count"],
		"tts_engine":         meta["tts_engine"],
		"ambient_sfx":        meta["ambient_sfx"],
		"blender_file":       meta["blender_file"],
		"waveform_report":    report,
		"warnings":           warnings,
	})
	h.log.Infow("Blender 2.5D video rendered", "job_id", jobID, "mode", req.RenderMode, "video", outFile)
}
