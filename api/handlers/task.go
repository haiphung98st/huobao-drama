package handlers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/drama-generator/backend/application/services"
	"github.com/drama-generator/backend/domain/models"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TaskHandler struct {
	db          *gorm.DB
	taskService *services.TaskService
	log         *logger.Logger
	storageDir  string
}

func NewTaskHandler(db *gorm.DB, log *logger.Logger, storageDir ...string) *TaskHandler {
	dir := ""
	if len(storageDir) > 0 {
		dir = storageDir[0]
	}
	return &TaskHandler{
		db:          db,
		taskService: services.NewTaskService(db, log),
		log:         log,
		storageDir:  dir,
	}
}

// GetTaskStatus returns status for a single async task.
func (h *TaskHandler) GetTaskStatus(c *gin.Context) {
	taskID := c.Param("task_id")

	task, err := h.taskService.GetTask(taskID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			response.NotFound(c, "Task not found")
			return
		}
		h.log.Errorw("Failed to get task", "error", err, "task_id", taskID)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, task)
}

// GetResourceTasks lists all async tasks for a given resource_id.
func (h *TaskHandler) GetResourceTasks(c *gin.Context) {
	resourceID := c.Query("resource_id")
	if resourceID == "" {
		response.BadRequest(c, "Missing resource_id parameter")
		return
	}

	tasks, err := h.taskService.GetTasksByResource(resourceID)
	if err != nil {
		h.log.Errorw("Failed to get resource tasks", "error", err, "resource_id", resourceID)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, tasks)
}

// GetPipelineHistory returns recent One-Click AI Video Studio runs filtered by mode.
// GET /api/v1/tasks/history?mode=remotion_vector|cartoon_cast|blender_25d|ai_storyboard&limit=40
func (h *TaskHandler) GetPipelineHistory(c *gin.Context) {
	modeParam := strings.TrimSpace(c.Query("mode"))
	limit := 40
	if raw := c.Query("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 100 {
			limit = v
		}
	}

	modeToType := map[string]string{
		"remotion_vector": "remotion_pipeline",
		"cartoon_cast":    "cartoon_cast_pipeline",
		"blender_25d":     "blender_25d_pipeline",
		"cpp_3d":          "cpp_3d_pipeline",
		"ai_storyboard":   "one_click_pipeline",
	}
	typeToMode := map[string]string{
		"remotion_pipeline":     "remotion_vector",
		"cartoon_cast_pipeline": "cartoon_cast",
		"blender_25d_pipeline":  "blender_25d",
		"cpp_3d_pipeline":       "cpp_3d",
		"one_click_pipeline":    "ai_storyboard",
	}

	var types []string
	if modeParam != "" && modeParam != "all" {
		if t, ok := modeToType[modeParam]; ok {
			types = []string{t}
		} else {
			response.BadRequest(c, "Unsupported mode filter: "+modeParam)
			return
		}
	} else {
		types = []string{
			"remotion_pipeline",
			"cartoon_cast_pipeline",
			"blender_25d_pipeline",
			"cpp_3d_pipeline",
			"one_click_pipeline",
		}
	}

	tasks, err := h.taskService.GetTasksByTypes(types, limit)
	if err != nil {
		h.log.Errorw("Failed to list pipeline history", "error", err)
		response.InternalError(c, err.Error())
		return
	}

	items := make([]gin.H, 0, len(tasks))
	for _, t := range tasks {
		meta := map[string]interface{}{}
		if strings.TrimSpace(t.Result) != "" {
			_ = json.Unmarshal([]byte(t.Result), &meta)
		}

		mode := typeToMode[t.Type]
		if m, ok := meta["mode"].(string); ok && m != "" {
			mode = m
		}

		videoURL, _ := meta["video_url"].(string)
		fileExists := false
		if videoURL != "" && h.storageDir != "" && strings.HasPrefix(videoURL, "/static/") {
			rel := strings.TrimPrefix(videoURL, "/static/")
			full := filepath.Join(h.storageDir, filepath.FromSlash(rel))
			if st, err := os.Stat(full); err == nil && !st.IsDir() {
				fileExists = true
			}
		}

		title, _ := meta["title"].(string)
		script, _ := meta["script"].(string)
		var dramaID uint
		if rawID, ok := meta["drama_id"].(float64); ok && rawID > 0 {
			dramaID = uint(rawID)
		}
		var episodeID uint
		if rawEpID, ok := meta["episode_id"].(float64); ok && rawEpID > 0 {
			episodeID = uint(rawEpID)
		}
		// Enrich legacy one_click_pipeline tasks from Drama/Episode records when title/script weren't stored in result JSON.
		if (title == "" || script == "") && dramaID > 0 {
			var drama models.Drama
			if err := h.db.Select("id", "title", "style").First(&drama, dramaID).Error; err == nil {
				if title == "" {
					title = drama.Title
				}
				if _, ok := meta["style"]; !ok && drama.Style != "" {
					meta["style"] = drama.Style
				}
			}
		}
		if script == "" && episodeID > 0 {
			var ep models.Episode
			if err := h.db.Select("id", "script_content").First(&ep, episodeID).Error; err == nil && ep.ScriptContent != nil {
				script = *ep.ScriptContent
			}
		}

		items = append(items, gin.H{
			"id":                 t.ID,
			"type":               t.Type,
			"mode":               mode,
			"status":             t.Status,
			"progress":           t.Progress,
			"error":              t.Error,
			"message":            t.Message,
			"created_at":         t.CreatedAt,
			"completed_at":       t.CompletedAt,
			"title":              title,
			"script":             script,
			"hook_top":           meta["hook_top"],
			"hook_main":          meta["hook_main"],
			"video_url":          videoURL,
			"subtitle_url":       meta["subtitle_url"],
			"file_exists":        fileExists,
			"resolution":         meta["resolution"],
			"total_duration_sec": meta["total_duration_sec"],
			"shot_count":         meta["shot_count"],
			"visual_style":       meta["visual_style"],
			"style":              meta["style"],
			"style_id":           meta["style_id"],
			"style_name":         meta["style_name"],
			"channel_name":       meta["channel_name"],
			"channel_preset":     meta["channel_preset"],
			"topic_prop":         meta["topic_prop"],
			"cta_mode":           meta["cta_mode"],
			"camera_25d":         meta["camera_25d"],
			"word_pop_caption":   meta["word_pop_caption"],
			"characters":         meta["characters"],
			"char_left":          meta["char_left"],
			"char_right":         meta["char_right"],
			"theme":              meta["theme"],
			"drama_id":           dramaID,
			"episode_id":         episodeID,
			"waveform_report":    meta["waveform_report"],
			"warnings":           meta["warnings"],
		})
	}

	response.Success(c, gin.H{
		"items": items,
		"total": len(items),
	})
}
