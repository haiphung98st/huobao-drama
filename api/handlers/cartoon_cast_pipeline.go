package handlers

import (
	"fmt"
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

type CartoonCastRequest struct {
	Title       string `json:"title" binding:"required"`
	Script      string `json:"script" binding:"required,min=10"`
	CharLeft    string `json:"char_left"`
	CharRight   string `json:"char_right"`
	Orientation string `json:"orientation"` // 9:16 | 16:9
	Theme       string `json:"theme"`       // sunset | morning | night
	Voice       string `json:"voice"`
}

// CartoonCastHandler integrates the locally extracted Cartoon Cast Studio (CCS-FREE-1)
// package as a standalone selectable rendering engine.
type CartoonCastHandler struct {
	db          *gorm.DB
	log         *logger.Logger
	taskService *services2.TaskService
	ffmpeg      *ffmpeg.FFmpeg
	storageDir  string
	ccsDir      string
	pythonBin   string
	builderPath string
}

func NewCartoonCastHandler(db *gorm.DB, log *logger.Logger, storageDir string) *CartoonCastHandler {
	cwd, _ := os.Getwd()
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
	return &CartoonCastHandler{
		db:          db,
		log:         log,
		taskService: services2.NewTaskService(db, log),
		ffmpeg:      ffmpeg.NewFFmpeg(log),
		storageDir:  storageDir,
		ccsDir:      ccsDir,
		pythonBin:   pyBin,
		builderPath: filepath.Join(cwd, "scripts", "build_cartoon_cast_job.py"),
	}
}

// Status reports whether Cartoon Cast Studio (CCS-FREE-1) is installed and ready on this machine.
// GET /api/v1/pipeline/cartoon-cast/status
func (h *CartoonCastHandler) Status(c *gin.Context) {
	_, errStudio := os.Stat(filepath.Join(h.ccsDir, "tools", "studio.mjs"))
	_, errNode := exec.LookPath("node")
	_, errFF := exec.LookPath("ffmpeg")
	castCount := 0
	if entries, err := os.ReadDir(filepath.Join(h.ccsDir, "cast")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				castCount++
			}
		}
	}
	sfxCount := 0
	if entries, err := os.ReadDir(filepath.Join(h.ccsDir, "sfx")); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				sfxCount++
			}
		}
	}
	ready := errStudio == nil && errNode == nil && errFF == nil
	response.Success(c, gin.H{
		"ready":       ready,
		"edition":     "CCS-FREE-1",
		"ccs_dir":     h.ccsDir,
		"cast_count":  castCount,
		"sfx_types":   sfxCount,
		"node_ok":     errNode == nil,
		"ffmpeg_ok":   errFF == nil,
		"license_url": "LICENSE.txt (free for videos, not for resale)",
	})
}

// Start runs Cartoon Cast Studio end-to-end:
// Edge TTS voiceover -> film.json & film.js -> cues.json -> sound.py mix (real CC0 SFX) ->
// studio.mjs render (Chrome canvas + joint gate + ffmpeg) -> waveform check.
// POST /api/v1/pipeline/cartoon-cast
func (h *CartoonCastHandler) Start(c *gin.Context) {
	var req CartoonCastRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if _, err := os.Stat(filepath.Join(h.ccsDir, "tools", "studio.mjs")); err != nil {
		response.BadRequest(c, "Cartoon Cast Studio not found at "+h.ccsDir)
		return
	}
	if strings.TrimSpace(req.CharLeft) == "" {
		req.CharLeft = "clerk"
	}
	if strings.TrimSpace(req.CharRight) == "" {
		req.CharRight = "grandma_modern"
	}
	if req.Orientation != "16:9" {
		req.Orientation = "9:16"
	}
	if strings.TrimSpace(req.Theme) == "" {
		req.Theme = "sunset"
	}
	if strings.TrimSpace(req.Voice) == "" {
		req.Voice = "vi-VN-HoaiMyNeural"
	}

	task, err := h.taskService.CreateTask("cartoon_cast_pipeline", fmt.Sprintf("ccs_%d", time.Now().Unix()))
	if err != nil {
		response.InternalError(c, "Failed to create Cartoon Cast task: "+err.Error())
		return
	}

	go h.run(task.ID, req)

	response.Success(c, gin.H{
		"task_id": task.ID,
		"status":  "pending",
		"edition": "CCS-FREE-1",
		"message": "Cartoon Cast Studio render started",
	})
}

func (h *CartoonCastHandler) run(taskID string, req CartoonCastRequest) {
	jobID := fmt.Sprintf("ccs_%d", time.Now().UnixNano()/1e6)
	filmDir := filepath.Join(os.TempDir(), "ccs_jobs", jobID)
	if err := os.MkdirAll(filmDir, 0o755); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to create film dir: %w", err))
		return
	}
	defer func() { _ = os.RemoveAll(filmDir) }()

	// Step 1: Build voice.wav (Edge TTS), film.json & film.js
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 18, "Synthesizing Vietnamese voiceover & building Cartoon Cast scene...")
	buildCmd := exec.Command(
		h.pythonBin, h.builderPath,
		"--film-dir", filmDir,
		"--title", req.Title,
		"--script", req.Script,
		"--char-left", req.CharLeft,
		"--char-right", req.CharRight,
		"--orientation", req.Orientation,
		"--theme", req.Theme,
		"--voice", req.Voice,
	)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		h.log.Errorw("Cartoon Cast builder failed", "output", string(out), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("scene build failed: %v (%s)", err, trimTail(string(out), 300)))
		return
	}

	// Step 2: Collect SFX cues + run Joint Gate via studio.mjs cues
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 40, "Collecting 131-library SFX cues & checking joints...")
	cuesCmd := exec.Command("node", filepath.Join("tools", "studio.mjs"), "cues", filmDir)
	cuesCmd.Dir = h.ccsDir
	cuesOut, err := cuesCmd.CombinedOutput()
	if err != nil {
		h.log.Errorw("Cartoon Cast cues failed", "output", string(cuesOut), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("cues extraction failed: %v (%s)", err, trimTail(string(cuesOut), 300)))
		return
	}

	// Step 3: Mix real CC0 SFX + voiceover via sound.py
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 55, "Mixing real CC0 sound effects with voiceover...")
	mixPath := filepath.Join(filmDir, "mix.wav")
	mixCmd := exec.Command(h.pythonBin, filepath.Join("tools", "sound.py"), "mix", filmDir, mixPath)
	mixCmd.Dir = h.ccsDir
	if out, err := mixCmd.CombinedOutput(); err != nil {
		h.log.Errorw("Cartoon Cast mix failed", "output", string(out), "error", err)
		// Fallback to raw voice.wav if mixing hits any issue
		mixPath = filepath.Join(filmDir, "voice.wav")
	}

	// Step 4: Render MP4 via studio.mjs render (--jobs=1 safe for 8 GB RAM Mac)
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 70, "Rendering Cartoon Cast Studio animation in headless Chrome...")
	mergedDir := filepath.Join(h.storageDir, "videos", "merged")
	_ = os.MkdirAll(mergedDir, 0o755)
	outName := fmt.Sprintf("cartoon_cast_%s.mp4", jobID)
	outPath := filepath.Join(mergedDir, outName)
	absOut, _ := filepath.Abs(outPath)

	renderCmd := exec.Command(
		"node", filepath.Join("tools", "studio.mjs"), "render",
		filmDir, absOut,
		"--audio", mixPath,
		"--jobs", "1",
	)
	renderCmd.Dir = h.ccsDir
	renderOut, err := renderCmd.CombinedOutput()
	if err != nil {
		h.log.Errorw("Cartoon Cast render failed", "output", string(renderOut), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("Cartoon Cast render failed: %v (%s)", err, trimTail(string(renderOut), 300)))
		return
	}

	// Step 5: Waveform check
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 94, "Checking audio waveform coverage...")
	report, werr := h.ffmpeg.CheckAudioWaveform(absOut)
	var warnings []string
	if werr != nil {
		warnings = append(warnings, "Waveform check skipped: "+werr.Error())
	} else if !report.Healthy {
		warnings = append(warnings, "Waveform reported low coverage or trailing drop.")
	}
	resStr := "1080x1920"
	if req.Orientation == "16:9" {
		resStr = "1920x1080"
	}
	dur := 0.0
	if report != nil {
		dur = report.DurationSec
	}

	_ = h.taskService.UpdateTaskResult(taskID, gin.H{
		"mode":               "cartoon_cast",
		"title":              req.Title,
		"script":             req.Script,
		"edition":            "CCS-FREE-1",
		"char_left":          req.CharLeft,
		"char_right":         req.CharRight,
		"theme":              req.Theme,
		"video_url":          "/static/videos/merged/" + outName,
		"resolution":         resStr,
		"total_duration_sec": dur,
		"shot_count":         1,
		"waveform_report":    report,
		"warnings":           warnings,
	})
	h.log.Infow("Cartoon Cast video rendered", "job_id", jobID, "video", outName)
}
