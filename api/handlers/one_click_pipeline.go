package handlers

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	services2 "github.com/drama-generator/backend/application/services"
	models "github.com/drama-generator/backend/domain/models"
	"github.com/drama-generator/backend/infrastructure/storage"
	"github.com/drama-generator/backend/pkg/config"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type OneClickRequest struct {
	Title          string  `json:"title" binding:"required"`
	Script         string  `json:"script" binding:"required,min=10"`
	Style          string  `json:"style"`
	AspectRatio    string  `json:"aspect_ratio"` // 9:16 or 16:9
	HookTop        string  `json:"hook_top"`
	HookMain       string  `json:"hook_main"`
	ImageModel     string  `json:"image_model"`
	VideoModel     string  `json:"video_model"`
	TextModel      string  `json:"text_model"`
	ReuseLibrary   *bool   `json:"reuse_library"`
	GenerateVideos bool    `json:"generate_videos"`
	BGMPath        string  `json:"bgm_path"`
	BGMVolume      float64 `json:"bgm_volume"`
}

// OneClickPipelineHandler runs the full end-to-end automated short-video pipeline
// from a single pasted script: extract cast/scenes -> reuse library -> generate images ->
// split storyboards -> generate frames -> (optional) generate videos -> Edge TTS + captions +
// BGM ducking + FFmpeg assembly + waveform check.
type OneClickPipelineHandler struct {
	db            *gorm.DB
	log           *logger.Logger
	taskService   *services2.TaskService
	charService   *services2.CharacterLibraryService
	imageService  *services2.ImageGenerationService
	videoService  *services2.VideoGenerationService
	sbService     *services2.StoryboardService
	audioHandler  *AudioToolsHandler
}

func NewOneClickPipelineHandler(
	db *gorm.DB,
	cfg *config.Config,
	log *logger.Logger,
	transferService *services2.ResourceTransferService,
	localStorage *storage.LocalStorage,
	aiService *services2.AIService,
	promptI18n *services2.PromptI18n,
	audioHandler *AudioToolsHandler,
) *OneClickPipelineHandler {
	return &OneClickPipelineHandler{
		db:           db,
		log:          log,
		taskService:  services2.NewTaskService(db, log),
		charService:  services2.NewCharacterLibraryService(db, log, cfg),
		imageService: services2.NewImageGenerationService(db, cfg, transferService, localStorage, log),
		videoService: services2.NewVideoGenerationService(db, transferService, localStorage, aiService, log, promptI18n),
		sbService:    services2.NewStoryboardService(db, cfg, log),
		audioHandler: audioHandler,
	}
}

// Start creates the drama & episode and kicks off the automated background pipeline.
// POST /api/v1/pipeline/one-click
func (h *OneClickPipelineHandler) Start(c *gin.Context) {
	var req OneClickRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	style := strings.TrimSpace(req.Style)
	if style == "" {
		style = "nha_be_tho"
	}
	aspect := strings.TrimSpace(req.AspectRatio)
	if aspect != "16:9" {
		aspect = "9:16"
	}
	reuseLib := true
	if req.ReuseLibrary != nil {
		reuseLib = *req.ReuseLibrary
	}

	drama := models.Drama{
		Title:         strings.TrimSpace(req.Title),
		Style:         style,
		TotalEpisodes: 1,
		Status:        "processing",
	}
	if err := h.db.Create(&drama).Error; err != nil {
		response.InternalError(c, "Failed to create drama: "+err.Error())
		return
	}

	script := strings.TrimSpace(req.Script)
	ep := models.Episode{
		DramaID:       drama.ID,
		EpisodeNum:    1,
		Title:         drama.Title,
		ScriptContent: &script,
		Status:        "processing",
	}
	if err := h.db.Create(&ep).Error; err != nil {
		response.InternalError(c, "Failed to create episode: "+err.Error())
		return
	}

	task, err := h.taskService.CreateTask("one_click_pipeline", fmt.Sprintf("%d", ep.ID))
	if err != nil {
		response.InternalError(c, "Failed to create pipeline task: "+err.Error())
		return
	}

	req.Style = style
	req.AspectRatio = aspect
	req.ReuseLibrary = &reuseLib

	go h.run(task.ID, drama.ID, ep.ID, req)

	response.Success(c, gin.H{
		"task_id":      task.ID,
		"drama_id":     drama.ID,
		"episode_id":   ep.ID,
		"status":       "pending",
		"aspect_ratio": aspect,
		"style":        style,
		"message":      "One-click video pipeline started",
	})
}

func (h *OneClickPipelineHandler) waitTask(taskID string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		t, err := h.taskService.GetTask(taskID)
		if err != nil {
			return err
		}
		switch t.Status {
		case "completed":
			return nil
		case "failed":
			return fmt.Errorf("%s", t.Error)
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("task %s timed out", taskID)
}

func (h *OneClickPipelineHandler) waitImage(imgID uint, timeout time.Duration) (*models.ImageGeneration, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var ig models.ImageGeneration
		if err := h.db.First(&ig, imgID).Error; err != nil {
			return nil, err
		}
		if ig.Status == models.ImageStatusCompleted {
			return &ig, nil
		}
		if ig.Status == models.ImageStatusFailed {
			msg := "image generation failed"
			if ig.ErrorMsg != nil {
				msg = *ig.ErrorMsg
			}
			return &ig, fmt.Errorf("%s", msg)
		}
		time.Sleep(2 * time.Second)
	}
	return nil, fmt.Errorf("image %d timed out", imgID)
}

func (h *OneClickPipelineHandler) waitVideo(vidID uint, timeout time.Duration) (*models.VideoGeneration, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		var vg models.VideoGeneration
		if err := h.db.First(&vg, vidID).Error; err != nil {
			return nil, err
		}
		if vg.Status == models.VideoStatusCompleted {
			return &vg, nil
		}
		if vg.Status == models.VideoStatusFailed {
			msg := "video generation failed"
			if vg.ErrorMsg != nil {
				msg = *vg.ErrorMsg
			}
			return &vg, fmt.Errorf("%s", msg)
		}
		time.Sleep(3 * time.Second)
	}
	return nil, fmt.Errorf("video %d timed out", vidID)
}

func (h *OneClickPipelineHandler) run(taskID string, dramaID, epID uint, req OneClickRequest) {
	var warnings []string
	epIDStr := fmt.Sprintf("%d", epID)
	dramaIDStr := fmt.Sprintf("%d", dramaID)

	imgSize := "720x1280"
	outW, outH := 1080, 1920
	if req.AspectRatio == "16:9" {
		imgSize = "1280x720"
		outW, outH = 1920, 1080
	}

	// Stage 1: Extract Characters
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 10, "Extracting characters from script...")
	if charTaskID, err := h.charService.ExtractCharactersFromScript(epID); err != nil {
		warnings = append(warnings, "Character extraction skipped: "+err.Error())
	} else if err := h.waitTask(charTaskID, 2*time.Minute); err != nil {
		warnings = append(warnings, "Character extraction error: "+err.Error())
	}

	// Stage 2: Reuse matching characters from Character Library (0 AI cost!)
	if req.ReuseLibrary != nil && *req.ReuseLibrary {
		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 25, "Matching characters from library...")
		var chars []models.Character
		var libs []models.CharacterLibrary
		_ = h.db.Where("drama_id = ?", dramaID).Find(&chars).Error
		_ = h.db.Find(&libs).Error
		libByName := make(map[string]models.CharacterLibrary, len(libs))
		for _, li := range libs {
			libByName[strings.ToLower(strings.TrimSpace(li.Name))] = li
		}
		for _, ch := range chars {
			if li, ok := libByName[strings.ToLower(strings.TrimSpace(ch.Name))]; ok {
				if err := h.charService.ApplyLibraryItemToCharacter(fmt.Sprintf("%d", ch.ID), fmt.Sprintf("%d", li.ID)); err == nil {
					h.log.Infow("One-click reused character from library", "character", ch.Name, "library_id", li.ID)
				}
			}
		}
	}

	// Stage 3: Extract Scene Backgrounds
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 35, "Extracting scene backgrounds...")
	if bgTaskID, err := h.imageService.ExtractBackgroundsForEpisode(epIDStr, req.TextModel, req.Style); err != nil {
		warnings = append(warnings, "Background extraction skipped: "+err.Error())
	} else if err := h.waitTask(bgTaskID, 2*time.Minute); err != nil {
		warnings = append(warnings, "Background extraction error: "+err.Error())
	}

	// Stage 4: Split Storyboards
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 50, "Splitting script into storyboard shots...")
	sbTaskID, err := h.sbService.GenerateStoryboard(epIDStr, req.TextModel)
	if err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("storyboard split failed: %w", err))
		return
	}
	if err := h.waitTask(sbTaskID, 3*time.Minute); err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("storyboard split failed: %w", err))
		return
	}

	// Stage 5: Generate missing character & scene images
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 62, "Generating character & scene reference images...")
	var chars []models.Character
	_ = h.db.Where("drama_id = ?", dramaID).Find(&chars).Error
	for _, ch := range chars {
		if ch.LocalPath != nil && *ch.LocalPath != "" {
			continue
		}
		prompt := ch.Name
		if ch.Appearance != nil && strings.TrimSpace(*ch.Appearance) != "" {
			prompt = *ch.Appearance
		}
		cid := ch.ID
		ig, err := h.imageService.GenerateImage(&services2.GenerateImageRequest{
			DramaID:     dramaIDStr,
			CharacterID: &cid,
			ImageType:   string(models.ImageTypeCharacter),
			Prompt:      prompt,
			Model:       req.ImageModel,
			Size:        imgSize,
		})
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Character '%s' image skipped: %v", ch.Name, err))
			continue
		}
		if res, err := h.waitImage(ig.ID, 2*time.Minute); err != nil {
			warnings = append(warnings, fmt.Sprintf("Character '%s' image failed: %v", ch.Name, err))
			if strings.Contains(err.Error(), "402") || strings.Contains(err.Error(), "INSUFFICIENT_BALANCE") {
				break
			}
		} else if res.LocalPath != nil {
			_ = h.db.Model(&ch).Updates(map[string]interface{}{"local_path": res.LocalPath, "image_url": res.ImageURL}).Error
		}
	}

	// Stage 6: Generate Storyboard Frame Images (characters FIRST -> background LAST)
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 72, "Generating storyboard frames...")
	var storyboards []models.Storyboard
	_ = h.db.Preload("Characters").Preload("Background").
		Where("episode_id = ?", epID).Order("storyboard_number ASC").Find(&storyboards).Error

	imageQuotaHit := false
	for idx, sb := range storyboards {
		if imageQuotaHit {
			break
		}
		pct := 72 + (idx*10)/maxInt(len(storyboards), 1)
		_ = h.taskService.UpdateTaskStatus(taskID, "processing", pct, fmt.Sprintf("Generating frame %d/%d...", idx+1, len(storyboards)))

		var refs []string
		for _, ch := range sb.Characters {
			if ch.LocalPath != nil && *ch.LocalPath != "" {
				refs = append(refs, *ch.LocalPath)
			}
		}
		if sb.Background != nil && sb.Background.LocalPath != nil && *sb.Background.LocalPath != "" {
			refs = append(refs, *sb.Background.LocalPath)
		}

		prompt := ""
		if sb.ImagePrompt != nil {
			prompt = *sb.ImagePrompt
		}
		if len(prompt) < 5 && sb.Action != nil {
			prompt = *sb.Action
		}
		if len(prompt) < 5 {
			continue
		}
		sbid := sb.ID
		ft := "first"
		ig, err := h.imageService.GenerateImage(&services2.GenerateImageRequest{
			DramaID:         dramaIDStr,
			StoryboardID:    &sbid,
			ImageType:       string(models.ImageTypeStoryboard),
			FrameType:       &ft,
			Prompt:          prompt,
			Model:           req.ImageModel,
			Size:            imgSize,
			ReferenceImages: refs,
		})
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("Shot #%d frame skipped: %v", sb.StoryboardNumber, err))
			continue
		}
		if _, err := h.waitImage(ig.ID, 2*time.Minute); err != nil {
			warnings = append(warnings, fmt.Sprintf("Shot #%d frame failed: %v", sb.StoryboardNumber, err))
			if strings.Contains(err.Error(), "402") || strings.Contains(err.Error(), "INSUFFICIENT_BALANCE") {
				imageQuotaHit = true
			}
		}
	}

	// Stage 6b (optional): Generate I2V Videos per shot
	if req.GenerateVideos {
		_ = h.taskService.UpdateTaskStatus(taskID, "processing", 84, "Generating AI videos for shots...")
		for idx, sb := range storyboards {
			var ig models.ImageGeneration
			if err := h.db.Where("storyboard_id = ? AND status = ?", sb.ID, models.ImageStatusCompleted).
				Order("created_at DESC").First(&ig).Error; err != nil || ig.LocalPath == nil {
				continue
			}
			vp := ""
			if sb.VideoPrompt != nil {
				vp = *sb.VideoPrompt
			}
			if len(vp) < 5 {
				vp = "Smooth natural motion matching the frame"
			}
			dur := sb.Duration
			if dur <= 0 || dur > 10 {
				dur = 5
			}
			mode := "single"
			sbid := sb.ID
			igid := ig.ID
			vg, err := h.videoService.GenerateVideo(&services2.GenerateVideoRequest{
				DramaID:        dramaIDStr,
				StoryboardID:   &sbid,
				ImageGenID:     &igid,
				ImageLocalPath: ig.LocalPath,
				ReferenceMode:  mode,
				Prompt:         vp,
				Model:          req.VideoModel,
				Duration:       &dur,
				AspectRatio:    &req.AspectRatio,
			})
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("Shot #%d video skipped: %v", sb.StoryboardNumber, err))
				continue
			}
			if _, err := h.waitVideo(vg.ID, 3*time.Minute); err != nil {
				warnings = append(warnings, fmt.Sprintf("Shot #%d video failed (%d/%d): %v", sb.StoryboardNumber, idx+1, len(storyboards), err))
				if strings.Contains(err.Error(), "402") || strings.Contains(err.Error(), "INSUFFICIENT_BALANCE") {
					break
				}
			}
		}
	}

	// Stage 7: Auto-Voiceover (Edge TTS) + Be Vietnam Pro Captions + BGM Ducking + Concat + Waveform Check
	_ = h.taskService.UpdateTaskStatus(taskID, "processing", 92, "Synthesizing voiceover, burning captions, and assembling final video...")
	assembleRes, err := h.audioHandler.RunAutoAssemble(epID, AutoAssembleRequest{
		BGMPath:   req.BGMPath,
		BGMVolume: req.BGMVolume,
		HookTop:   req.HookTop,
		HookMain:  req.HookMain,
		Width:     outW,
		Height:    outH,
	})
	if err != nil {
		h.taskService.UpdateTaskError(taskID, fmt.Errorf("auto-assemble failed: %w", err))
		return
	}

	if existingW, ok := assembleRes["warnings"].([]string); ok {
		warnings = append(warnings, existingW...)
	}
	assembleRes["mode"] = "ai_storyboard"
	assembleRes["title"] = req.Title
	assembleRes["script"] = req.Script
	assembleRes["style"] = req.Style
	assembleRes["hook_top"] = req.HookTop
	assembleRes["hook_main"] = req.HookMain
	assembleRes["drama_id"] = dramaID
	assembleRes["episode_id"] = epID
	assembleRes["warnings"] = warnings

	_ = h.db.Model(&models.Drama{}).Where("id = ?", dramaID).Update("status", "completed").Error
	_ = h.taskService.UpdateTaskResult(taskID, assembleRes)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Keep unused import check satisfied cleanly in Go when needed.
var _ = http.StatusOK
