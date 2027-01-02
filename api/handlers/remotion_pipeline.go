package handlers

import (
	"encoding/json"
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

type RemotionBeatInput struct {
	ID            string     `json:"id,omitempty"`
	Scene         string     `json:"scene"`
	Speaker       string     `json:"speaker,omitempty"`
	Line1         string     `json:"line1"`
	Line2         string     `json:"line2"`
	Accent        string     `json:"accent,omitempty"`
	Badge         string     `json:"badge,omitempty"`
	Text          string     `json:"text"`
	LabelLeft     string     `json:"labelLeft,omitempty"`
	LabelRight    string     `json:"labelRight,omitempty"`
	FeaturedLabel string     `json:"featuredLabel,omitempty"`
	Criteria      [][]string `json:"criteria,omitempty"`
}

type RemotionPipelineRequest struct {
	Title          string              `json:"title" binding:"required"`
	ChannelName    string              `json:"channel_name"`
	ChannelPreset  string              `json:"channel_preset"`
	TopicProp      string              `json:"topic_prop"` // auto | bottles | diaper | money | phone | book | cream | thermometer
	CTAMode        string              `json:"cta_mode"`   // cta_cart | cta_follow
	CTAText        string              `json:"cta_text"`
	VisualStyle    string              `json:"visual_style"` // pastel | comic_doodle | explainer_graphic | storybook | vn_comic_2d | science_explainer | maternity_2d
	Voice          string              `json:"voice"`        // vi-VN-HoaiMyNeural | vi-VN-NamMinhNeural | macos:Linh
	VoiceRate      string              `json:"voice_rate"`   // +0% | +8% | +14%
	Camera25D      bool                `json:"camera_25d"`
	WordPopCaption bool                `json:"word_pop_caption"`
	Script         string              `json:"script"`
	HookTop        string              `json:"hook_top"`
	HookMain       string              `json:"hook_main"`
	LabelLeft      string              `json:"label_left"`
	LabelRight     string              `json:"label_right"`
	Beats          []RemotionBeatInput `json:"beats"`
}

// RemotionPipelineHandler renders 100% vector SVG animated episodes
// ("Thỏ's Little World" v3 template) with zero paid video API calls.
type RemotionPipelineHandler struct {
	db          *gorm.DB
	log         *logger.Logger
	taskService *services2.TaskService
	ffmpeg      *ffmpeg.FFmpeg
	storageDir  string
	remotionDir string
	pythonBin   string
}

func NewRemotionPipelineHandler(db *gorm.DB, log *logger.Logger, storageDir string) *RemotionPipelineHandler {
	cwd, _ := os.Getwd()
	remotionDir := os.Getenv("REMOTION_PROJECT_DIR")
	if remotionDir == "" {
		remotionDir = filepath.Clean(filepath.Join(cwd, "..", "nha-be-tho-motion"))
	}
	pythonBin := os.Getenv("EDGE_TTS_PYTHON")
	if pythonBin == "" {
		candidate := filepath.Join(cwd, ".venv-tts", "bin", "python")
		if _, err := os.Stat(candidate); err == nil {
			pythonBin = candidate
		} else {
			pythonBin = "python3"
		}
	}
	return &RemotionPipelineHandler{
		db:          db,
		log:         log,
		taskService: services2.NewTaskService(db, log),
		ffmpeg:      ffmpeg.NewFFmpeg(log),
		storageDir:  storageDir,
		remotionDir: remotionDir,
		pythonBin:   pythonBin,
	}
}

// Start creates a background task to synthesize Vietnamese Edge TTS + kalimba BGM
// and render the crisp 1080x1920 30fps Remotion vector SVG explainer video.
// POST /api/v1/pipeline/remotion
func (h *RemotionPipelineHandler) Start(c *gin.Context) {
	var req RemotionPipelineRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if len(strings.TrimSpace(req.Script)) < 10 && len(req.Beats) == 0 {
		response.BadRequest(c, "Either script (min 10 chars) or beats list is required")
		return
	}
	if strings.TrimSpace(req.ChannelPreset) == "" {
		req.ChannelPreset = "tho_little_world"
	}
	if strings.TrimSpace(req.TopicProp) == "" {
		req.TopicProp = "auto"
	}
	if strings.TrimSpace(req.ChannelName) == "" {
		req.ChannelName = "Thỏ's Little World"
	}

	// Ensure Remotion workspace exists
	scriptPath := filepath.Join(h.remotionDir, "generate_dynamic_episode.py")
	if _, err := os.Stat(scriptPath); err != nil {
		response.InternalError(c, "Remotion project not found at "+h.remotionDir)
		return
	}

	task, err := h.taskService.CreateTask("remotion_pipeline", fmt.Sprintf("tlw_%d", time.Now().Unix()))
	if err != nil {
		response.InternalError(c, "Failed to create render task: "+err.Error())
		return
	}

	go h.run(task.ID, req)

	response.Success(c, gin.H{
		"task_id":      task.ID,
		"channel_name": req.ChannelName,
		"status":       "pending",
		"message":      "Thỏ's Little World vector render started",
	})
}

func (h *RemotionPipelineHandler) run(taskID string, req RemotionPipelineRequest) {
	jobID := fmt.Sprintf("tlw_%d", time.Now().UnixNano()/1e6)
	workDir := filepath.Join(h.remotionDir, ".tmp_jobs", jobID)
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to create job dir: %w", err))
		return
	}
	// Clean temp working files and copied job audio after completion
	defer func() {
		_ = os.RemoveAll(workDir)
		_ = os.Remove(filepath.Join(h.remotionDir, "public", "audio", "jobs", jobID+".mp3"))
	}()

	inputJSONPath := filepath.Join(workDir, "input.json")
	propsJSONPath := filepath.Join(workDir, "props.json")

	payload := map[string]interface{}{
		"title":          strings.TrimSpace(req.Title),
		"channelName":    strings.TrimSpace(req.ChannelName),
		"channelPreset":  strings.TrimSpace(req.ChannelPreset),
		"topicProp":      strings.TrimSpace(req.TopicProp),
		"ctaMode":        strings.TrimSpace(req.CTAMode),
		"ctaText":        strings.TrimSpace(req.CTAText),
		"visualStyle":    strings.TrimSpace(req.VisualStyle),
		"voice":          strings.TrimSpace(req.Voice),
		"voiceRate":      strings.TrimSpace(req.VoiceRate),
		"camera25d":      req.Camera25D,
		"wordPopCaption": req.WordPopCaption,
		"script":         strings.TrimSpace(req.Script),
		"hookTop":        strings.TrimSpace(req.HookTop),
		"hookMain":       strings.TrimSpace(req.HookMain),
		"labelLeft":      strings.TrimSpace(req.LabelLeft),
		"labelRight":     strings.TrimSpace(req.LabelRight),
	}
	if len(req.Beats) > 0 {
		payload["beats"] = req.Beats
	}
	rawIn, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to encode input JSON: %w", err))
		return
	}
	if err := os.WriteFile(inputJSONPath, rawIn, 0o644); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to write input JSON: %w", err))
		return
	}

	isExplainer := strings.TrimSpace(req.VisualStyle) == "explainer_graphic"
	isVnComic := strings.TrimSpace(req.VisualStyle) == "vn_comic_2d"
	isScience := strings.TrimSpace(req.VisualStyle) == "science_explainer"
	isMaternity := strings.TrimSpace(req.VisualStyle) == "maternity_2d"
	compositionID := "NhaBeThoExplainer"
	outFileName := fmt.Sprintf("tho_little_world_%s.mp4", jobID)
	var parsedProps struct {
		TotalSec float64       `json:"totalSec"`
		Beats    []interface{} `json:"beats"`
		Warnings []string      `json:"warnings"`
	}
	var ttsEngine string

	if isMaternity {
		compositionID = "MaternityDemo"
		outFileName = fmt.Sprintf("maternity_2d_%s.mp4", jobID)
		cwd, _ := os.Getwd()
		builder := filepath.Join(cwd, "scripts", "build_maternity_job.py")
		audioName := fmt.Sprintf("maternity_%s.wav", jobID)
		workDir := filepath.Join(os.TempDir(), "maternity_jobs", jobID)
		_ = os.MkdirAll(workDir, 0o755)
		defer func() {
			_ = os.RemoveAll(workDir)
			_ = os.Remove(filepath.Join(h.remotionDir, "public", audioName))
		}()

		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 20, "Synthesizing warm Vietnamese narration & -14 LUFS audio...")
		matVoice := strings.TrimSpace(req.Voice)
		if matVoice == "" {
			matVoice = "vieneu:truc_ly"
		}
		matRate := strings.TrimSpace(req.VoiceRate)
		if matRate == "" {
			matRate = "+3%"
		}
		matCmd := exec.Command(
			h.pythonBin, builder,
			"--script", req.Script,
			"--work-dir", workDir,
			"--public-dir", filepath.Join(h.remotionDir, "public"),
			"--audio-name", audioName,
			"--props-out", propsJSONPath,
			"--voice", matVoice,
			"--rate", matRate,
			"--title", req.Title,
		)
		if out, err := matCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Maternity 2D builder failed", "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("Maternity 2D build failed: %v (%s)", err, string(out)))
			return
		}
		propsBytes, err := os.ReadFile(propsJSONPath)
		if err != nil {
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to read Maternity 2D props: %w", err))
			return
		}
		var ep struct {
			TotalSec  float64       `json:"totalSec"`
			Beats     []interface{} `json:"beats"`
			TTSEngine string        `json:"ttsEngine"`
			Warnings  []string      `json:"warnings"`
		}
		_ = json.Unmarshal(propsBytes, &ep)
		parsedProps.TotalSec = ep.TotalSec
		parsedProps.Beats = ep.Beats
		parsedProps.Warnings = ep.Warnings
		ttsEngine = ep.TTSEngine
	} else if isScience {
		compositionID = "ScienceHostDemo"
		outFileName = fmt.Sprintf("science_2d_%s.mp4", jobID)
		cwd, _ := os.Getwd()
		builder := filepath.Join(cwd, "scripts", "build_science_job.py")
		audioName := fmt.Sprintf("science_%s.wav", jobID)
		workDir := filepath.Join(os.TempDir(), "science_jobs", jobID)
		_ = os.MkdirAll(workDir, 0o755)
		defer func() {
			_ = os.RemoveAll(workDir)
			_ = os.Remove(filepath.Join(h.remotionDir, "public", audioName))
		}()

		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 20, "Synthesizing Vietnamese science narration & -14 LUFS audio...")
		sciVoice := strings.TrimSpace(req.Voice)
		if sciVoice == "" {
			sciVoice = "vieneu:truc_ly"
		}
		sciRate := strings.TrimSpace(req.VoiceRate)
		if sciRate == "" {
			sciRate = "+4%"
		}
		sciCmd := exec.Command(
			h.pythonBin, builder,
			"--script", req.Script,
			"--work-dir", workDir,
			"--public-dir", filepath.Join(h.remotionDir, "public"),
			"--audio-name", audioName,
			"--props-out", propsJSONPath,
			"--voice", sciVoice,
			"--rate", sciRate,
			"--title", req.Title,
		)
		if out, err := sciCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Science 2D builder failed", "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("Science 2D build failed: %v (%s)", err, string(out)))
			return
		}
		propsBytes, err := os.ReadFile(propsJSONPath)
		if err != nil {
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to read Science 2D props: %w", err))
			return
		}
		var ep struct {
			TotalSec  float64       `json:"totalSec"`
			Beats     []interface{} `json:"beats"`
			TTSEngine string        `json:"ttsEngine"`
			Warnings  []string      `json:"warnings"`
		}
		_ = json.Unmarshal(propsBytes, &ep)
		parsedProps.TotalSec = ep.TotalSec
		parsedProps.Beats = ep.Beats
		parsedProps.Warnings = ep.Warnings
		ttsEngine = ep.TTSEngine
	} else if isVnComic {
		compositionID = "VnComic2DShowcase"
		outFileName = fmt.Sprintf("vn_comic_2d_%s.mp4", jobID)
		cwd, _ := os.Getwd()
		builder := filepath.Join(cwd, "scripts", "build_vn_comic_job.py")
		audioName := fmt.Sprintf("vn_comic_%s.wav", jobID)
		workDir := filepath.Join(os.TempDir(), "vn_comic_jobs", jobID)
		_ = os.MkdirAll(workDir, 0o755)
		defer func() {
			_ = os.RemoveAll(workDir)
			_ = os.Remove(filepath.Join(h.remotionDir, "public", audioName))
		}()

		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 20, "Synthesizing Vietnamese narration, CC0 VN comedy SFX & -14 LUFS mix...")
		vnVoice := strings.TrimSpace(req.Voice)
		if vnVoice == "" {
			vnVoice = "vieneu:truc_ly"
		}
		vnRate := strings.TrimSpace(req.VoiceRate)
		if vnRate == "" {
			vnRate = "+4%"
		}
		vnCmd := exec.Command(
			h.pythonBin, builder,
			"--script", req.Script,
			"--work-dir", workDir,
			"--public-dir", filepath.Join(h.remotionDir, "public"),
			"--audio-name", audioName,
			"--props-out", propsJSONPath,
			"--voice", vnVoice,
			"--rate", vnRate,
			"--title", req.Title,
		)
		if out, err := vnCmd.CombinedOutput(); err != nil {
			h.log.Errorw("VN Comic 2D builder failed", "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("VN Comic 2D build failed: %v (%s)", err, string(out)))
			return
		}
		propsBytes, err := os.ReadFile(propsJSONPath)
		if err != nil {
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to read VN Comic props: %w", err))
			return
		}
		var ep struct {
			TotalSec  float64       `json:"totalSec"`
			Beats     []interface{} `json:"beats"`
			TTSEngine string        `json:"ttsEngine"`
			Warnings  []string      `json:"warnings"`
		}
		_ = json.Unmarshal(propsBytes, &ep)
		parsedProps.TotalSec = ep.TotalSec
		parsedProps.Beats = ep.Beats
		parsedProps.Warnings = ep.Warnings
		ttsEngine = ep.TTSEngine
	} else if isExplainer {
		compositionID = "CableExplainerClone"
		outFileName = fmt.Sprintf("explainer_2d_%s.mp4", jobID)
		cwd, _ := os.Getwd()
		builder := filepath.Join(cwd, "scripts", "build_explainer_graphic.py")
		ccsDir := os.Getenv("CARTOON_CAST_DIR")
		if ccsDir == "" {
			ccsDir = filepath.Clean(filepath.Join(cwd, "..", "cartoon-cast-studio"))
		}
		audioName := fmt.Sprintf("explainer_%s.wav", jobID)
		workDir := filepath.Join(os.TempDir(), "explainer_jobs", jobID)
		_ = os.MkdirAll(workDir, 0o755)
		defer func() {
			_ = os.RemoveAll(workDir)
			_ = os.Remove(filepath.Join(h.remotionDir, "public", audioName))
		}()

		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 20, "Synthesizing single-voice Vietnamese narration & CC0 SFX hits...")
		expVoice := strings.TrimSpace(req.Voice)
		if expVoice == "" {
			expVoice = "vi-VN-HoaiMyNeural"
		}
		expRate := strings.TrimSpace(req.VoiceRate)
		if expRate == "" {
			expRate = "+8%"
		}
		expCmd := exec.Command(
			h.pythonBin, builder,
			"--script", req.Script,
			"--work-dir", workDir,
			"--public-dir", filepath.Join(h.remotionDir, "public"),
			"--audio-name", audioName,
			"--props-out", propsJSONPath,
			"--ccs-dir", ccsDir,
			"--voice", expVoice,
			"--rate", expRate,
		)
		out, err := expCmd.CombinedOutput()
		if err != nil {
			h.log.Errorw("Explainer audio build failed", "job_id", jobID, "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("Explainer build failed: %v (%s)", err, trimTail(string(out), 300)))
			return
		}
		for _, ln := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(ln, "[explainer] RESULT ") {
				var meta struct {
					TotalSec  float64 `json:"total_sec"`
					ShotCount int     `json:"shot_count"`
					TTSEngine string  `json:"tts_engine"`
				}
				_ = json.Unmarshal([]byte(strings.TrimPrefix(ln, "[explainer] RESULT ")), &meta)
				parsedProps.TotalSec = meta.TotalSec
				parsedProps.Beats = make([]interface{}, meta.ShotCount)
				ttsEngine = meta.TTSEngine
			}
		}
	} else {
		// Stage 1: Synthesize pure vi-VN-HoaiMyNeural voiceover + SFX + kalimba BGM (-15 LUFS)
		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 20, "Synthesizing Vietnamese Edge TTS voiceover & warm kalimba BGM...")
		ttsCmd := exec.Command(
			h.pythonBin,
			filepath.Join(h.remotionDir, "generate_dynamic_episode.py"),
			"--input", inputJSONPath,
			"--job-id", jobID,
			"--out-props", propsJSONPath,
		)
		ttsCmd.Dir = h.remotionDir
		if out, err := ttsCmd.CombinedOutput(); err != nil {
			h.log.Errorw("Remotion TTS failed", "job_id", jobID, "output", string(out), "error", err)
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("TTS/audio build failed: %v (%s)", err, trimTail(string(out), 300)))
			return
		}

		// Parse generated props to report exact duration and shot count
		propsBytes, err := os.ReadFile(propsJSONPath)
		if err != nil {
			h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to read generated props: %w", err))
			return
		}
		_ = json.Unmarshal(propsBytes, &parsedProps)
	}

	// Stage 2: Render crisp 1080x1920 30fps Remotion vector SVG video
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 55, "Rendering 1080x1920 vector SVG animation with Remotion...")
	mergedDir := filepath.Join(h.storageDir, "videos", "merged")
	if err := os.MkdirAll(mergedDir, 0o755); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("failed to create merged dir: %w", err))
		return
	}
	outVideoPath := filepath.Join(mergedDir, outFileName)
	absOutVideoPath, _ := filepath.Abs(outVideoPath)

	remCmd := exec.Command(
		"npx", "remotion", "render",
		"src/index.ts", compositionID,
		absOutVideoPath,
		"--props="+propsJSONPath,
		"--codec=h264",
		"--crf=20",
		"--pixel-format=yuv420p",
		"--concurrency=2",
	)
	remCmd.Dir = h.remotionDir
	if out, err := remCmd.CombinedOutput(); err != nil {
		h.log.Errorw("Remotion render failed", "job_id", jobID, "output", string(out), "error", err)
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("Remotion render failed: %v (%s)", err, trimTail(string(out), 300)))
		return
	}

	// Stage 3: Mandatory audio waveform check
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 90, "Checking audio waveform coverage...")
	report, err := h.ffmpeg.CheckAudioWaveform(absOutVideoPath)
	warnings := parsedProps.Warnings
	if err != nil {
		warnings = append(warnings, "Waveform check skipped: "+err.Error())
	} else if !report.Healthy {
		warnings = append(warnings, "Waveform reported low coverage or trailing drop; please review audio.")
	}

	result := gin.H{
		"mode":               "remotion_vector",
		"title":              req.Title,
		"script":             req.Script,
		"hook_top":           req.HookTop,
		"hook_main":          req.HookMain,
		"channel_name":       req.ChannelName,
		"channel_preset":     req.ChannelPreset,
		"topic_prop":         req.TopicProp,
		"cta_mode":           req.CTAMode,
		"visual_style":       req.VisualStyle,
		"voice":              req.Voice,
		"voice_rate":         req.VoiceRate,
		"tts_engine":         ttsEngine,
		"camera_25d":         req.Camera25D,
		"word_pop_caption":   req.WordPopCaption,
		"video_url":          "/static/videos/merged/" + outFileName,
		"resolution":         "1080x1920",
		"total_duration_sec": parsedProps.TotalSec,
		"shot_count":         len(parsedProps.Beats),
		"waveform_report":    report,
		"warnings":           warnings,
	}
	_ = h.taskService.UpdateTaskResult(taskID, result)
	h.log.Infow("Remotion vector episode rendered", "job_id", jobID, "video", outFileName, "shots", len(parsedProps.Beats))
}

func trimTail(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[len(s)-maxLen:]
}
