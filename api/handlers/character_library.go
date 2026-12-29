package handlers

import (
	"fmt"
	"strconv"
	"strings"

	services2 "github.com/drama-generator/backend/application/services"
	"github.com/drama-generator/backend/infrastructure/storage"
	"github.com/drama-generator/backend/pkg/config"
	"github.com/drama-generator/backend/pkg/logger"
	"github.com/drama-generator/backend/pkg/response"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type CharacterLibraryHandler struct {
	libraryService *services2.CharacterLibraryService
	imageService   *services2.ImageGenerationService
	log            *logger.Logger
}

func NewCharacterLibraryHandler(db *gorm.DB, cfg *config.Config, log *logger.Logger, transferService *services2.ResourceTransferService, localStorage *storage.LocalStorage) *CharacterLibraryHandler {
	return &CharacterLibraryHandler{
		libraryService: services2.NewCharacterLibraryService(db, log, cfg),
		imageService:   services2.NewImageGenerationService(db, cfg, transferService, localStorage, log),
		log:            log,
	}
}

// ListLibraryItems 获取角色库列表
func (h *CharacterLibraryHandler) ListLibraryItems(c *gin.Context) {

	var query services2.CharacterLibraryQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 || query.PageSize > 100 {
		query.PageSize = 20
	}

	items, total, err := h.libraryService.ListLibraryItems(&query)
	if err != nil {
		h.log.Errorw("Failed to list library items", "error", err)
		response.InternalError(c, "Failed to load character library")
		return
	}

	response.SuccessWithPagination(c, items, total, query.Page, query.PageSize)
}

// CreateLibraryItem 添加到角色库
func (h *CharacterLibraryHandler) CreateLibraryItem(c *gin.Context) {

	var req services2.CreateLibraryItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	item, err := h.libraryService.CreateLibraryItem(&req)
	if err != nil {
		h.log.Errorw("Failed to create library item", "error", err)
		response.InternalError(c, "Failed to add item to character library")
		return
	}

	response.Created(c, item)
}

// GetLibraryItem 获取角色库项详情
func (h *CharacterLibraryHandler) GetLibraryItem(c *gin.Context) {

	itemID := c.Param("id")

	item, err := h.libraryService.GetLibraryItem(itemID)
	if err != nil {
		if err.Error() == "library item not found" {
			response.NotFound(c, "Library item not found")
			return
		}
		h.log.Errorw("Failed to get library item", "error", err)
		response.InternalError(c, "Failed to fetch library item")
		return
	}

	response.Success(c, item)
}

// DeleteLibraryItem 删除角色库项
func (h *CharacterLibraryHandler) DeleteLibraryItem(c *gin.Context) {

	itemID := c.Param("id")

	if err := h.libraryService.DeleteLibraryItem(itemID); err != nil {
		if err.Error() == "library item not found" {
			response.NotFound(c, "Library item not found")
			return
		}
		h.log.Errorw("Failed to delete library item", "error", err)
		response.InternalError(c, "Failed to delete library item")
		return
	}

	response.Success(c, gin.H{"message": "Deleted successfully"})
}

// UploadCharacterImage 上传角色图片
func (h *CharacterLibraryHandler) UploadCharacterImage(c *gin.Context) {

	characterID := c.Param("id")

	// TODO: 处理文件上传
	// 这里需要实现文件上传逻辑，保存到OSS或本地
	// 暂时使用简单的实现
	var req struct {
		ImageURL string `json:"image_url" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := h.libraryService.UploadCharacterImage(characterID, req.ImageURL); err != nil {
		if err.Error() == "character not found" {
			response.NotFound(c, "Character not found")
			return
		}
		if err.Error() == "unauthorized" {
			response.Forbidden(c, "Unauthorized")
			return
		}
		h.log.Errorw("Failed to upload character image", "error", err)
		response.InternalError(c, "Upload failed")
		return
	}

	response.Success(c, gin.H{"message": "Uploaded successfully"})
}

// ApplyLibraryItemToCharacter 从角色库应用形象
func (h *CharacterLibraryHandler) ApplyLibraryItemToCharacter(c *gin.Context) {

	characterID := c.Param("id")

	var req struct {
		LibraryItemID interface{} `json:"library_item_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	var libraryItemID string
	switch v := req.LibraryItemID.(type) {
	case string:
		libraryItemID = strings.TrimSpace(v)
	case float64:
		libraryItemID = strconv.FormatUint(uint64(v), 10)
	default:
		libraryItemID = strings.TrimSpace(fmt.Sprint(v))
	}
	if libraryItemID == "" {
		response.BadRequest(c, "library_item_id is required")
		return
	}

	if err := h.libraryService.ApplyLibraryItemToCharacter(characterID, libraryItemID); err != nil {
		if err.Error() == "library item not found" {
			response.NotFound(c, "Library item not found")
			return
		}
		if err.Error() == "character not found" {
			response.NotFound(c, "Character not found")
			return
		}
		if err.Error() == "unauthorized" {
			response.Forbidden(c, "Unauthorized")
			return
		}
		h.log.Errorw("Failed to apply library item", "error", err)
		response.InternalError(c, "Failed to apply library item")
		return
	}

	response.Success(c, gin.H{"message": "Applied successfully"})
}

// AddCharacterToLibrary 将角色添加到角色库
func (h *CharacterLibraryHandler) AddCharacterToLibrary(c *gin.Context) {

	characterID := c.Param("id")

	var req struct {
		Category *string `json:"category"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		// 允许空body
		req.Category = nil
	}

	item, err := h.libraryService.AddCharacterToLibrary(characterID, req.Category)
	if err != nil {
		if err.Error() == "character not found" {
			response.NotFound(c, "Character not found")
			return
		}
		if err.Error() == "unauthorized" {
			response.Forbidden(c, "Unauthorized")
			return
		}
		if err.Error() == "Character does not have an image yet" || err.Error() == "character has no image" {
			response.BadRequest(c, "Character does not have an image yet")
			return
		}
		h.log.Errorw("Failed to add character to library", "error", err)
		response.InternalError(c, "Failed to add character to library")
		return
	}

	response.Created(c, item)
}

// UpdateCharacter 更新角色信息
func (h *CharacterLibraryHandler) UpdateCharacter(c *gin.Context) {

	characterID := c.Param("id")

	var req services2.UpdateCharacterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if err := h.libraryService.UpdateCharacter(characterID, &req); err != nil {
		if err.Error() == "character not found" {
			response.NotFound(c, "Character not found")
			return
		}
		if err.Error() == "unauthorized" {
			response.Forbidden(c, "Unauthorized")
			return
		}
		h.log.Errorw("Failed to update character", "error", err)
		response.InternalError(c, "Update failed")
		return
	}

	response.Success(c, gin.H{"message": "Updated successfully"})
}

// DeleteCharacter 删除单个角色
func (h *CharacterLibraryHandler) DeleteCharacter(c *gin.Context) {

	characterIDStr := c.Param("id")
	characterID, err := strconv.ParseUint(characterIDStr, 10, 32)
	if err != nil {
		response.BadRequest(c, "Invalid character ID")
		return
	}

	if err := h.libraryService.DeleteCharacter(uint(characterID)); err != nil {
		h.log.Errorw("Failed to delete character", "error", err, "id", characterID)
		if err.Error() == "character not found" {
			response.NotFound(c, "Character not found")
			return
		}
		if err.Error() == "unauthorized" {
			response.Forbidden(c, "Not authorized to delete this character")
			return
		}
		response.InternalError(c, "Delete failed")
		return
	}

	response.Success(c, gin.H{"message": "Character deleted"})
}

// ExtractCharacters 从剧本提取角色
func (h *CharacterLibraryHandler) ExtractCharacters(c *gin.Context) {
	episodeIDStr := c.Param("episode_id")
	episodeID, err := strconv.ParseUint(episodeIDStr, 10, 32)
	if err != nil {
		response.BadRequest(c, "Invalid episode_id")
		return
	}

	taskID, err := h.libraryService.ExtractCharactersFromScript(uint(episodeID))
	if err != nil {
		h.log.Errorw("Failed to extract characters", "error", err)
		response.InternalError(c, err.Error())
		return
	}

	response.Success(c, gin.H{"task_id": taskID, "message": "Character extraction task submitted"})
}
