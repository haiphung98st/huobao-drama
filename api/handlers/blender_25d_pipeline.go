package handlers

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	services2 "github.com/drama-generator/backend/application/services"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Blender25DHandler integrates the optional real 3D Blender 2.5D pipeline
// (Mac-adapted wrapper for paper-cutout characters inside 3D rooms).
type Blender25DHandler struct {
	db          *gorm.DB
	log         *logger.Logger
	taskService *services2.TaskService
	storageDir  string
	scriptsDir  string
}

func NewBlender25DHandler(db *gorm.DB, log *logger.Logger, storageDir string) *Blender25DHandler {
	scriptsDir := os.Getenv("BLENDER_25D_DIR")
	if scriptsDir == "" {
		scriptsDir = "/tmp/hoat-hinh-2.5d-blender/2.5D_scripts"
	}
	return &Blender25DHandler{
		db:          db,
		log:         log,
		taskService: services2.NewTaskService(db, log),
		storageDir:  storageDir,
		scriptsDir:  scriptsDir,
	}
}

func findBlenderBinary() string {
	if p, err := exec.LookPath("blender"); err == nil {
		return p
	}
	candidates := []string{
		"/Applications/Blender.app/Contents/MacOS/Blender",
		"/opt/homebrew/bin/blender",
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
	Title       string `json:"title" binding:"required"`
	Script      string `json:"script"`
	RenderStills bool  `json:"render_stills"`
}

// Start runs the real Blender 2.5D pipeline (generates characters -> textures -> 3D .blend -> stills/frames)
// when Blender is installed; otherwise returns an explicit, helpful 400 error.
// POST /api/v1/pipeline/blender25d
func (h *Blender25DHandler) Start(c *gin.Context) {
	var req Blender25DRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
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
		"task_id": task.ID,
		"status":  "pending",
		"message": "Blender 2.5D render started",
	})
}

func (h *Blender25DHandler) run(taskID, blenderBin string, req Blender25DRequest) {
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 15, "Generating 2D cutout characters & textures...")
	pyBin := "python3"
	for _, cmd := range []string{"make_chars.py", "make_textures.py"} {
		c := exec.Command(pyBin, filepath.Join("blender", cmd))
		c.Dir = h.scriptsDir
		if out, err := c.CombinedOutput(); err != nil {
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("%s failed: %v (%s)", cmd, err, trimTail(string(out), 250)))
			return
		}
	}

	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 45, "Building 3D Blender scene (attic / soundstage / street)...")
	buildCmd := exec.Command(blenderBin, "-b", "--python", filepath.Join("blender", "build_scene.py"))
	buildCmd.Dir = h.scriptsDir
	if out, err := buildCmd.CombinedOutput(); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("Blender build_scene failed: %v (%s)", err, trimTail(string(out), 250)))
		return
	}

	blendFile := filepath.Join(h.scriptsDir, "blender", "episode.blend")
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 75, "Rendering Blender 2.5D stills...")
	stillsCmd := exec.Command(blenderBin, "-b", blendFile, "--python", filepath.Join("blender", "stills.py"))
	stillsCmd.Dir = h.scriptsDir
	if out, err := stillsCmd.CombinedOutput(); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("Blender stills failed: %v (%s)", err, trimTail(string(out), 250)))
		return
	}

	// Stitch stills into a preview MP4 inside data/storage/videos/merged/
	stillsDir := filepath.Join(h.scriptsDir, "blender", "renders", "stills")
	outFile := fmt.Sprintf("blender25d_preview_%d.mp4", time.Now().Unix())
	outDir := filepath.Join(h.storageDir, "videos", "merged")
	_ = os.MkdirAll(outDir, 0o755)
	outPath := filepath.Join(outDir, outFile)

	pattern := filepath.Join(stillsDir, "*.png")
	ff := exec.Command(
		"ffmpeg", "-y", "-framerate", "1", "-pattern_type", "glob", "-i", pattern,
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-r", "30", outPath,
	)
	if out, err := ff.CombinedOutput(); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("FFmpeg stitch failed: %v (%s)", err, trimTail(string(out), 250)))
		return
	}

	_ = h.taskService.UpdateTaskResult(taskID, gin.H{
		"mode":         "blender_25d",
		"title":        req.Title,
		"script":       req.Script,
		"video_url":    "/static/videos/merged/" + strings.TrimSpace(outFile),
		"resolution":   "1080x1920",
		"shot_count":   20,
		"blender_file": blendFile,
	})
}
