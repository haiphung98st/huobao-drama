package handlers

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
)

type CartoonCastMultiCutItem struct {
	CutNumber  int      `json:"cut_number"`
	Title      string   `json:"title"`
	Theme      string   `json:"theme"`
	Characters []string `json:"characters"`
	Props      []string `json:"props"`
	Dialogue   string   `json:"dialogue"`
}

type CartoonCastMultiCutRequest struct {
	Title       string                    `json:"title" binding:"required"`
	Orientation string                    `json:"orientation"` // 9:16 | 16:9
	Voice       string                    `json:"voice"`
	Cuts        []CartoonCastMultiCutItem `json:"cuts" binding:"required,min=1,max=6"`
}

// StartMultiCut renders 1..6 storyboard cuts sequentially via Cartoon Cast Studio
// and concatenates them into a single MP4 with unified audio & waveform check.
// POST /api/v1/pipeline/cartoon-cast/multi-cut
func (h *CartoonCastHandler) StartMultiCut(c *gin.Context) {
	var req CartoonCastMultiCutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.Orientation != "16:9" {
		req.Orientation = "9:16"
	}
	if strings.TrimSpace(req.Voice) == "" {
		req.Voice = "vi-VN-HoaiMyNeural"
	}

	// Validate each cut's character IDs and clean inputs up front
	for i := range req.Cuts {
		cut := &req.Cuts[i]
		if strings.TrimSpace(cut.Dialogue) == "" {
			response.BadRequest(c, fmt.Sprintf("Cut #%d is missing dialogue", i+1))
			return
		}
		if strings.TrimSpace(cut.Theme) == "" {
			cut.Theme = "sunset"
		}
		cleanChars := make([]string, 0, len(cut.Characters))
		for _, rawID := range cut.Characters {
			id := strings.TrimSpace(rawID)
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
			cleanChars = append(cleanChars, id)
		}
		if len(cleanChars) == 0 {
			cleanChars = []string{"clerk", "grandma_modern"}
		}
		if len(cleanChars) > 6 {
			cleanChars = cleanChars[:6]
		}
		cut.Characters = cleanChars
		if cut.CutNumber <= 0 {
			cut.CutNumber = i + 1
		}
		if strings.TrimSpace(cut.Title) == "" {
			cut.Title = fmt.Sprintf("%s - Cut %d", req.Title, cut.CutNumber)
		}
	}

	task, err := h.taskService.CreateTask("cartoon_cast_pipeline", fmt.Sprintf("ccs_mc_%d", time.Now().Unix()))
	if err != nil {
		response.InternalError(c, "Failed to create Multi-Cut task: "+err.Error())
		return
	}

	go h.runMultiCut(task.ID, req)

	response.Success(c, gin.H{
		"task_id":   task.ID,
		"status":    "pending",
		"edition":   "CCS-FREE-1",
		"cut_count": len(req.Cuts),
		"message":   fmt.Sprintf("Multi-cut render started (%d cuts)", len(req.Cuts)),
	})
}

func (h *CartoonCastHandler) runMultiCut(taskID string, req CartoonCastMultiCutRequest) {
	jobID := fmt.Sprintf("mc_%d", time.Now().UnixNano()/1e6)
	workDir := filepath.Join(os.TempDir(), "ccs_jobs", jobID)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to create multi-cut work dir: %w", err))
		return
	}
	defer func() { _ = os.RemoveAll(workDir) }()

	total := len(req.Cuts)
	cutMP4s := make([]string, 0, total)
	allChars := make([]string, 0, 6)
	seenChar := make(map[string]bool)

	for i, cut := range req.Cuts {
		for _, cid := range cut.Characters {
			if !seenChar[cid] {
				seenChar[cid] = true
				allChars = append(allChars, cid)
			}
		}

		basePct := 5 + (i * 80 / total)
		spanPct := 80 / total
		label := fmt.Sprintf("Cut %d/%d (%s)", i+1, total, cut.Theme)

		cutDir := filepath.Join(workDir, fmt.Sprintf("cut_%d", i+1))
		if err := os.MkdirAll(cutDir, 0o755); err != nil {
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("%s dir failed: %w", label, err))
			return
		}

		charLeft := cut.Characters[0]
		charRight := ""
		if len(cut.Characters) > 1 {
			charRight = cut.Characters[1]
		}

		// Step 1: Build voiceover + film.json + film.js
		_ = h.taskService.UpdateTaskStatus(taskID, "processing", basePct, label+": building scene & voice...")
		buildCmd := exec.Command(
			h.pythonBin, h.builderPath,
			"--film-dir", cutDir,
			"--title", cut.Title,
			"--script", cut.Dialogue,
			"--characters", strings.Join(cut.Characters, ","),
			"--char-left", charLeft,
			"--char-right", charRight,
			"--orientation", req.Orientation,
			"--theme", cut.Theme,
			"--props", strings.Join(cut.Props, ","),
			"--voice", req.Voice,
		)
		if out, err := buildCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Multi-cut builder failed", "cut", i+1, "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("%s build failed: %v (%s)", label, err, trimTail(string(out), 240)))
			return
		}

		// Step 2: Collect SFX cues & check joints
		cuesCmd := exec.Command("node", filepath.Join("tools", "studio.mjs"), "cues", cutDir)
		cuesCmd.Dir = h.ccsDir
		if out, err := cuesCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Multi-cut cues failed", "cut", i+1, "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("%s cues failed: %v (%s)", label, err, trimTail(string(out), 240)))
			return
		}

		// Step 3: Mix real CC0 SFX + voiceover
		mixPath := filepath.Join(cutDir, "mix.wav")
		mixCmd := exec.Command(h.pythonBin, filepath.Join("tools", "sound.py"), "mix", cutDir, mixPath)
		mixCmd.Dir = h.ccsDir
		if out, err := mixCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Multi-cut mix failed", "cut", i+1, "output", string(out), "error", err)
			mixPath = filepath.Join(cutDir, "voice.wav")
		}
		// Step 3b: Broadcast audio mastering (-9 dB ducking + -14 LUFS loudnorm) via audio_fx (MIT)
		mixPath = h.masterAudioFX(mixPath, filepath.Join(cutDir, "master.wav"), cut.Theme)

		// Step 4: Render cut MP4 (--jobs=1 safe for 8 GB RAM)
		_ = h.taskService.UpdateTaskStatus(taskID, "processing", basePct+spanPct/2, label+": rendering animation...")
		cutOut := filepath.Join(workDir, fmt.Sprintf("cut_%d.mp4", i+1))
		renderCmd := exec.Command(
			"node", filepath.Join("tools", "studio.mjs"), "render",
			cutDir, cutOut,
			"--audio", mixPath,
			"--jobs", "1",
		)
		renderCmd.Dir = h.ccsDir
		if out, err := renderCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Multi-cut render failed", "cut", i+1, "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("%s render failed: %v (%s)", label, err, trimTail(string(out), 240)))
			return
		}

		cutMP4s = append(cutMP4s, cutOut)
		// Clean up per-cut frames/audio immediately to keep disk usage small
		_ = os.RemoveAll(cutDir)
	}

	// Step 5: Concatenate all cuts cleanly with FFmpeg
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 88, fmt.Sprintf("Concatenating %d cuts into final MP4...", total))
	concatFile := filepath.Join(workDir, "concat.txt")
	var sb strings.Builder
	for _, p := range cutMP4s {
		sb.WriteString("file '")
		sb.WriteString(strings.ReplaceAll(p, "'", "'\\''"))
		sb.WriteString("'\n")
	}
	if err := os.WriteFile(concatFile, []byte(sb.String()), 0o644); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to write concat list: %w", err))
		return
	}

	mergedDir := filepath.Join(h.storageDir, "videos", "merged")
	_ = os.MkdirAll(mergedDir, 0o755)
	outName := fmt.Sprintf("cartoon_cast_multicut_%s.mp4", jobID)
	outPath := filepath.Join(mergedDir, outName)
	absOut, _ := filepath.Abs(outPath)

	concatCmd := exec.Command(
		"ffmpeg", "-y", "-v", "error",
		"-f", "concat", "-safe", "0", "-i", concatFile,
		"-c:v", "libx264", "-crf", "23", "-preset", "veryfast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k",
		"-movflags", "+faststart",
		absOut,
	)
	if out, err := concatCmd.CombinedOutput(); err != nil {
		h.log.Errorw("Multi-cut ffmpeg concat failed", "output", string(out), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("ffmpeg concat failed: %v (%s)", err, trimTail(string(out), 240)))
		return
	}

	// Step 6: Waveform check
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 96, "Checking merged audio waveform coverage...")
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
		"mode":         "cartoon_cast",
		"title":        req.Title,
		"edition":      "CCS-FREE-1",
		"cut_count":    total,
		"characters":   allChars,
		"orientation":  req.Orientation,
		"resolution":   resStr,
		"duration_sec": dur,
		"video_url":    "/static/videos/merged/" + outName,
		"warnings":     warnings,
	})
}
