package handlers

import (
	"strconv"
	"strings"

	services2 "github.com/drama-generator/backend/application/services"
	models "github.com/drama-generator/backend/domain/models"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SceneHandler struct {
	db           *gorm.DB
	sceneService *services2.StoryboardCompositionService
	log          *logger.Logger
}

func NewSceneHandler(db *gorm.DB, log *logger.Logger, imageGenService *services2.ImageGenerationService) *SceneHandler {
	return &SceneHandler{
		db:           db,
		sceneService: services2.NewStoryboardCompositionService(db, log, imageGenService),
		log:          log,
	}
}

// ListSceneLibrary returns previously generated scene backgrounds across all dramas
// so users can reuse them in new projects without paying to regenerate.
func (h *SceneHandler) ListSceneLibrary(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	limit := 60
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 200 {
		limit = l
	}

	query := h.db.Model(&models.Scene{}).
		Where("(image_url IS NOT NULL AND image_url != '') OR (local_path IS NOT NULL AND local_path != '')")
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("location LIKE ? OR prompt LIKE ?", like, like)
	}

	var scenes []models.Scene
	if err := query.Order("updated_at DESC").Limit(limit * 2).Find(&scenes).Error; err != nil {
		response.InternalError(c, err.Error())
		return
	}

	// Deduplicate by local_path or image_url so the picker stays clean.
	seen := make(map[string]bool)
	items := make([]gin.H, 0, len(scenes))
	for _, sc := range scenes {
		key := ""
		if sc.LocalPath != nil && *sc.LocalPath != "" {
			key = *sc.LocalPath
		} else if sc.ImageURL != nil {
			key = *sc.ImageURL
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		label := sc.Location
		if sc.Time != "" {
			label = sc.Location + " (" + sc.Time + ")"
		}
		items = append(items, gin.H{
			"id":         sc.ID,
			"drama_id":   sc.DramaID,
			"name":       label,
			"location":   sc.Location,
			"time":       sc.Time,
			"prompt":     sc.Prompt,
			"image_url":  sc.ImageURL,
			"local_path": sc.LocalPath,
		})
		if len(items) >= limit {
			break
		}
	}

	response.Success(c, gin.H{
		"items": items,
		"total": len(items),
	})
}

func (h *SceneHandler) GetStoryboardsForEpisode(c *gin.Context) {
	episodeID := c.Param("episode_id")

	storyboards, err := h.sceneService.GetScenesForEpisode(episodeID)
	if err != nil {
		h.log.Errorw("Failed to get storyboards for episode", "error", err, "episode_id", episodeID)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, gin.H{
		"storyboards": storyboards,
		"total":       len(storyboards),
	})
}

func (h *SceneHandler) UpdateScene(c *gin.Context) {
	sceneID := c.Param("scene_id")

	var req services2.UpdateSceneInfoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	if err := h.sceneService.UpdateSceneInfo(sceneID, &req); err != nil {
		h.log.Errorw("Failed to update scene", "error", err, "scene_id", sceneID)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, gin.H{"message": "Scene updated successfully"})
}

func (h *SceneHandler) GenerateSceneImage(c *gin.Context) {
	var req services2.GenerateSceneImageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	imageGen, err := h.sceneService.GenerateSceneImage(&req)
	if err != nil {
		h.log.Errorw("Failed to generate scene image", "error", err)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, gin.H{
		"message":          "Scene image generation started",
		"image_generation": imageGen,
	})
}

func (h *SceneHandler) UpdateScenePrompt(c *gin.Context) {
	sceneID := c.Param("scene_id")

	var req services2.UpdateScenePromptRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	if err := h.sceneService.UpdateScenePrompt(sceneID, &req); err != nil {
		h.log.Errorw("Failed to update scene prompt", "error", err, "scene_id", sceneID)
		if err.Error() == "scene not found" {
			response.NotFound(c, "Scene not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, gin.H{"message": "Scene prompt updated"})
}

func (h *SceneHandler) DeleteScene(c *gin.Context) {
	sceneID := c.Param("scene_id")

	if err := h.sceneService.DeleteScene(sceneID); err != nil {
		h.log.Errorw("Failed to delete scene", "error", err, "scene_id", sceneID)
		if err.Error() == "scene not found" {
			response.NotFound(c, "Scene not found")
			return
		}
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, gin.H{"message": "Scene deleted"})
}

func (h *SceneHandler) CreateScene(c *gin.Context) {
	var req services2.CreateSceneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request")
		return
	}

	if req.DramaID == 0 {
		response.BadRequest(c, "drama_id is required")
		return
	}

	scene, err := h.sceneService.CreateScene(&req)
	if err != nil {
		h.log.Errorw("Failed to create scene", "error", err)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, scene)
}
