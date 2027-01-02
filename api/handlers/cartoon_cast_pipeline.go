package handlers

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	services2 "github.com/drama-generator/backend/application/services"
	"github.com/drama-generator/backend/infrastructure/external/ffmpeg"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var validCCSIDRe = regexp.MustCompile(`^[a-z0-9_]+$`)

type CartoonCastRequest struct {
	Title       string   `json:"title" binding:"required"`
	Script      string   `json:"script" binding:"required,min=10"`
	Characters  []string `json:"characters"`
	CharLeft    string   `json:"char_left"`
	CharRight   string   `json:"char_right"`
	Orientation string   `json:"orientation"` // 9:16 | 16:9
	Theme       string   `json:"theme"`       // sunset | morning | night
	Props       []string `json:"props"`       // bamboo | starfruit | cottage | lanterns | temple
	Voice       string   `json:"voice"`
}

type CartoonCastMember struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Category string `json:"category"`
	Preview  string `json:"preview"`
}

type CartoonCastGroup struct {
	Category string              `json:"category"`
	Items    []CartoonCastMember `json:"items"`
}

func humanizeCastID(id string) string {
	parts := strings.Split(id, "_")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func (h *CartoonCastHandler) parseCastCatalog() ([]CartoonCastGroup, []CartoonCastMember) {
	castMD := filepath.Join(h.ccsDir, "cast", "CAST.md")
	data, err := os.ReadFile(castMD)
	if err != nil {
		// Fallback to directory scan if CAST.md is missing
		entries, derr := os.ReadDir(filepath.Join(h.ccsDir, "cast"))
		if derr != nil {
			return nil, nil
		}
		var all []CartoonCastMember
		for _, e := range entries {
			if e.IsDir() && validCCSIDRe.MatchString(e.Name()) {
				all = append(all, CartoonCastMember{
					ID:       e.Name(),
					Label:    humanizeCastID(e.Name()),
					Category: "Cast",
					Preview:  "/api/v1/pipeline/cartoon-cast/preview/" + e.Name(),
				})
			}
		}
		return []CartoonCastGroup{{Category: "Cast", Items: all}}, all
	}

	headingRe := regexp.MustCompile(`^##\s+([^(]+?)(?:\s*\(\d+\))?\s*$`)
	idRe := regexp.MustCompile("`([a-z0-9_]+)`")
	var groups []CartoonCastGroup
	var all []CartoonCastMember
	catIdx := -1
	seen := map[string]bool{}

	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if m := headingRe.FindStringSubmatch(line); m != nil {
			cat := strings.TrimSpace(m[1])
			groups = append(groups, CartoonCastGroup{Category: cat, Items: []CartoonCastMember{}})
			catIdx = len(groups) - 1
			continue
		}
		if catIdx < 0 || !strings.Contains(line, "`") {
			continue
		}
		cat := groups[catIdx].Category
		for _, m := range idRe.FindAllStringSubmatch(line, -1) {
			cid := m[1]
			if seen[cid] {
				continue
			}
			if _, serr := os.Stat(filepath.Join(h.ccsDir, "cast", cid)); serr != nil {
				continue
			}
			seen[cid] = true
			item := CartoonCastMember{
				ID:       cid,
				Label:    humanizeCastID(cid),
				Category: cat,
				Preview:  "/api/v1/pipeline/cartoon-cast/preview/" + cid,
			}
			groups[catIdx].Items = append(groups[catIdx].Items, item)
			all = append(all, item)
		}
	}
	return groups, all
}

// ListCast returns all 167 Cartoon Cast Studio characters grouped by category.
// GET /api/v1/pipeline/cartoon-cast/cast
func (h *CartoonCastHandler) ListCast(c *gin.Context) {
	groups, all := h.parseCastCatalog()
	response.Success(c, gin.H{
		"total":         len(all),
		"groups":        groups,
		"items":         all,
		"contact_sheet": "/api/v1/pipeline/cartoon-cast/contact-sheet",
	})
}

// PreviewChar serves a character's 34_smile.webp avatar directly from the local package.
// GET /api/v1/pipeline/cartoon-cast/preview/:id
func (h *CartoonCastHandler) PreviewChar(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !validCCSIDRe.MatchString(id) {
		response.BadRequest(c, "Invalid character id")
		return
	}
	p := filepath.Join(h.ccsDir, "cast", id, "34_smile.webp")
	if _, err := os.Stat(p); err != nil {
		response.NotFound(c, "Character preview not found")
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(p)
}

// ContactSheet serves cast/contact-sheet.jpg directly from the local package.
// GET /api/v1/pipeline/cartoon-cast/contact-sheet
func (h *CartoonCastHandler) ContactSheet(c *gin.Context) {
	p := filepath.Join(h.ccsDir, "cast", "contact-sheet.jpg")
	if _, err := os.Stat(p); err != nil {
		response.NotFound(c, "Contact sheet not found")
		return
	}
	c.Header("Cache-Control", "public, max-age=86400")
	c.File(p)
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
	var chars []string
	for _, raw := range req.Characters {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if !validCCSIDRe.MatchString(id) {
			response.BadRequest(c, "Invalid character id: "+id)
			return
		}
		if _, err := os.Stat(filepath.Join(h.ccsDir, "cast", id)); err != nil {
			response.BadRequest(c, "Character not found in Cartoon Cast library: "+id)
			return
		}
		chars = append(chars, id)
	}
	if len(chars) == 0 {
		left := strings.TrimSpace(req.CharLeft)
		right := strings.TrimSpace(req.CharRight)
		if left == "" {
			left = "clerk"
		}
		if right == "" {
			right = "grandma_modern"
		}
		chars = []string{left, right}
	}
	if len(chars) > 6 {
		chars = chars[:6]
	}
	req.Characters = chars
	req.CharLeft = chars[0]
	if len(chars) > 1 {
		req.CharRight = chars[1]
	} else {
		req.CharRight = ""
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
		"--characters", strings.Join(req.Characters, ","),
		"--char-left", req.CharLeft,
		"--char-right", req.CharRight,
		"--orientation", req.Orientation,
		"--theme", req.Theme,
		"--props", strings.Join(req.Props, ","),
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

	// Step 3b: Broadcast audio mastering (-9 dB sidechain ducking + -14 LUFS loudnorm) via audio_fx (MIT)
	mixPath = h.masterAudioFX(mixPath, filepath.Join(filmDir, "master.wav"), req.Theme)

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
		"characters":         req.Characters,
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

func bgmPresetForTheme(theme string) string {
	switch theme {
	case "morning":
		return "bento_warm"
	case "night":
		return "docu_drone"
	default:
		return "minimal_pad"
	}
}

// masterAudioFX runs MIT audio_fx/mix_master.py to add subtle procedural BGM,
// -9 dB sidechain ducking under voiceover, and -14 LUFS YouTube/TikTok loudness mastering.
// Falls back cleanly to inWav if mix_master.py is missing or fails.
func (h *CartoonCastHandler) masterAudioFX(inWav, outWav, theme string) string {
	script := filepath.Join(filepath.Dir(h.builderPath), "audio_fx", "mix_master.py")
	if _, err := os.Stat(script); err != nil {
		return inWav
	}
	cmd := exec.Command(
		h.pythonBin, script,
		"--duration", "0",
		"--bgm", bgmPresetForTheme(theme),
		"--bgm-gain", "0.14",
		"--voice", inWav,
		"--voice-offset", "0",
		"--out", outWav,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		h.log.Warnw("audio_fx mastering skipped (fallback to raw mix)", "error", err, "output", trimTail(string(out), 200))
		return inWav
	}
	return outWav
}
