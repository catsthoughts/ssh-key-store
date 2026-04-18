package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/yourorg/ssh-key-store/internal/domain"
	"github.com/yourorg/ssh-key-store/internal/service"
	"go.uber.org/zap"
)

// debugErrors, when true, makes handlers include raw error text in 5xx JSON
// responses under "details". This is wired from config.Security.DebugErrors
// at startup via SetDebugErrors and MUST remain false in production.
var debugErrors bool

// SetDebugErrors toggles the debug-errors mode process-wide.
// Called exactly once from main() after the config is loaded.
func SetDebugErrors(v bool) {
	debugErrors = v
}

// internalError builds a 5xx JSON payload. In debug mode, includes err.Error().
func internalError(err error) gin.H {
	body := gin.H{"error": "internal server error"}
	if debugErrors && err != nil {
		body["details"] = err.Error()
	}
	return body
}

// KeyHandler handles HTTP requests related to SSH keys
type KeyHandler struct {
	keyService     *service.KeyService
	contourService *service.ContourService // optional, used to resolve contour names for grouping
	logger         *zap.Logger
}

func NewKeyHandler(keyService *service.KeyService, logger *zap.Logger) *KeyHandler {
	return &KeyHandler{keyService: keyService, logger: logger}
}

// WithContourService injects a ContourService so the handler can enrich
// responses with contour names (used by the by-username lookup).
func (h *KeyHandler) WithContourService(cs *service.ContourService) *KeyHandler {
	h.contourService = cs
	return h
}

// AddKeyHandler handles POST /api/v1/contours/:contourId/keys
func (h *KeyHandler) AddKeyHandler(c *gin.Context) {
	contourID, err := parseUUID(c, "contourId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid contour id"})
		return
	}

	userInfo := mustGetUser(c)
	if userInfo == nil {
		return
	}

	var req struct {
		PublicKey string `json:"public_key" binding:"required"`
		Name      string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	key, err := h.keyService.AddKey(c.Request.Context(), contourID, userInfo.ID, userInfo.Username, req.PublicKey, req.Name)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidKey):
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ssh public key"})
		case errors.Is(err, domain.ErrKeyAlreadyExists):
			c.JSON(http.StatusConflict, gin.H{"error": "key already exists in this contour"})
		case errors.Is(err, domain.ErrInvalidContour):
			c.JSON(http.StatusNotFound, gin.H{"error": "contour not found or inactive"})
		default:
			h.logger.Error("AddKey failed",
				zap.Error(err),
				zap.String("contour_id", contourID.String()),
				zap.String("user_id", userInfo.ID),
				zap.String("username", userInfo.Username),
			)
			c.JSON(http.StatusInternalServerError, internalError(err))
		}
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"id":          key.ID.String(),
		"fingerprint": key.Fingerprint,
		"name":        key.Name,
		"contour_id":  key.ContourID.String(),
		"uploaded_at": key.CreatedAt,
	})
}

// GetMyKeysHandler handles GET /api/v1/my/keys
func (h *KeyHandler) GetMyKeysHandler(c *gin.Context) {
	userInfo := mustGetUser(c)
	if userInfo == nil {
		return
	}

	var contourID *uuid.UUID
	if contourIDStr := c.Query("contour_id"); contourIDStr != "" {
		id, err := uuid.Parse(contourIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid contour id"})
			return
		}
		contourID = &id
	}

	keys, err := h.keyService.GetUserKeys(c.Request.Context(), userInfo.ID, contourID)
	if err != nil {
		h.logger.Error("GetUserKeys failed",
			zap.Error(err),
			zap.String("user_id", userInfo.ID),
		)
		c.JSON(http.StatusInternalServerError, internalError(err))
		return
	}

	response := make([]gin.H, len(keys))
	for i, k := range keys {
		response[i] = gin.H{
			"id":          k.ID.String(),
			"contour_id":  k.ContourID.String(),
			"username":    k.Username,
			"public_key":  k.PublicKey,
			"name":        k.Name,
			"fingerprint": k.Fingerprint,
			"uploaded_at": k.CreatedAt,
		}
	}

	c.JSON(http.StatusOK, gin.H{"keys": response})
}

// GetKeysByUsernameHandler handles GET /api/v1/users/:username/keys
// Returns all keys owned by the given username, grouped by contour.
// Public endpoint (no auth): keys are public SSH keys by design.
// Query param: contour_id=<uuid> (optional) to restrict to a single contour.
func (h *KeyHandler) GetKeysByUsernameHandler(c *gin.Context) {
	username := strings.TrimSpace(c.Param("username"))
	if username == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username required"})
		return
	}

	var contourID *uuid.UUID
	if contourIDStr := c.Query("contour_id"); contourIDStr != "" {
		id, err := uuid.Parse(contourIDStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid contour id"})
			return
		}
		contourID = &id
	}

	keys, err := h.keyService.GetKeysByUsername(c.Request.Context(), username, contourID)
	if err != nil {
		h.logger.Error("GetKeysByUsername failed",
			zap.Error(err),
			zap.String("username", username),
		)
		c.JSON(http.StatusInternalServerError, internalError(err))
		return
	}

	// Group keys by contour_id
	type contourGroup struct {
		ContourID   string  `json:"contour_id"`
		ContourName string  `json:"contour_name"`
		Keys        []gin.H `json:"keys"`
	}
	groups := make(map[uuid.UUID]*contourGroup)
	order := make([]uuid.UUID, 0)

	for _, k := range keys {
		g, ok := groups[k.ContourID]
		if !ok {
			g = &contourGroup{
				ContourID: k.ContourID.String(),
				Keys:      make([]gin.H, 0, 1),
			}
			groups[k.ContourID] = g
			order = append(order, k.ContourID)
		}
		g.Keys = append(g.Keys, gin.H{
			"id":          k.ID.String(),
			"contour_id":  k.ContourID.String(),
			"username":    k.Username,
			"public_key":  k.PublicKey,
			"name":        k.Name,
			"fingerprint": k.Fingerprint,
			"uploaded_at": k.CreatedAt,
		})
	}

	// Resolve contour names (best-effort; fallback to empty string)
	if h.contourService != nil {
		for id, g := range groups {
			if ct, err := h.contourService.GetContour(c.Request.Context(), id); err == nil && ct != nil {
				g.ContourName = ct.Name
			}
		}
	}

	result := make([]contourGroup, 0, len(order))
	for _, id := range order {
		result = append(result, *groups[id])
	}

	c.JSON(http.StatusOK, gin.H{
		"username":   username,
		"total_keys": len(keys),
		"contours":   result,
	})
}

// DeleteKeyHandler handles DELETE /api/v1/contours/:contourId/keys/:keyId
func (h *KeyHandler) DeleteKeyHandler(c *gin.Context) {
	contourID, err := parseUUID(c, "contourId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid contour id"})
		return
	}

	keyID, err := parseUUID(c, "keyId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid key id"})
		return
	}

	userInfo := mustGetUser(c)
	if userInfo == nil {
		return
	}

	isAdmin := getIsAdmin(c)

	// Pass contourID to the service so it enforces that the key belongs to
	// the contour in the URL path (prevents path spoofing).
	if err := h.keyService.DeleteKey(c.Request.Context(), keyID, &contourID, userInfo.ID, isAdmin); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "key not found"})
		case errors.Is(err, domain.ErrUnauthorized):
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not your key"})
		default:
			h.logger.Error("DeleteKey failed",
				zap.Error(err),
				zap.String("key_id", keyID.String()),
				zap.String("user_id", userInfo.ID),
				zap.Bool("is_admin", isAdmin),
			)
			c.JSON(http.StatusInternalServerError, internalError(err))
		}
		return
	}

	c.Status(http.StatusNoContent)
}

// ContourHandler handles HTTP requests related to contours
type ContourHandler struct {
	contourService *service.ContourService
	logger         *zap.Logger
}

func NewContourHandler(contourService *service.ContourService, logger *zap.Logger) *ContourHandler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &ContourHandler{contourService: contourService, logger: logger}
}

// CreateContourHandler handles POST /api/v1/admin/contours
func (h *ContourHandler) CreateContourHandler(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	userInfo := mustGetUser(c)
	if userInfo == nil {
		return
	}

	contour, err := h.contourService.CreateContour(c.Request.Context(), req.Name, req.Description, userInfo.ID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrAlreadyExists):
			c.JSON(http.StatusConflict, gin.H{"error": "contour with this name already exists"})
		default:
			h.logger.Error("CreateContour failed",
				zap.Error(err),
				zap.String("name", req.Name),
				zap.String("created_by", userInfo.ID),
			)
			body := gin.H{"error": "failed to create contour"}
			if debugErrors {
				body["details"] = err.Error()
			}
			c.JSON(http.StatusInternalServerError, body)
		}
		return
	}

	c.JSON(http.StatusCreated, contourToResponse(contour))
}

// ListContoursHandler handles GET /api/v1/admin/contours (admin: all contours)
func (h *ContourHandler) ListContoursHandler(c *gin.Context) {
	contours, err := h.contourService.ListContours(c.Request.Context())
	if err != nil {
		h.logger.Error("ListContours failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, internalError(err))
		return
	}

	response := make([]gin.H, len(contours))
	for i, ct := range contours {
		response[i] = contourToResponse(&ct)
	}

	c.JSON(http.StatusOK, gin.H{"contours": response})
}

// ListActiveContoursHandler handles GET /api/v1/contours (public: active contours only)
func (h *ContourHandler) ListActiveContoursHandler(c *gin.Context) {
	contours, err := h.contourService.ListContours(c.Request.Context())
	if err != nil {
		h.logger.Error("ListActiveContours failed", zap.Error(err))
		c.JSON(http.StatusInternalServerError, internalError(err))
		return
	}

	response := make([]gin.H, 0, len(contours))
	for _, ct := range contours {
		if ct.IsActive {
			response = append(response, gin.H{
				"id":   ct.ID.String(),
				"name": ct.Name,
			})
		}
	}

	c.JSON(http.StatusOK, gin.H{"contours": response})
}

// GetContourHandler handles GET /api/v1/admin/contours/:id
func (h *ContourHandler) GetContourHandler(c *gin.Context) {
	id, err := parseUUID(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	contour, err := h.contourService.GetContour(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "contour not found"})
		return
	}

	c.JSON(http.StatusOK, contourToResponse(contour))
}

// UpdateContourHandler handles PUT /api/v1/admin/contours/:id
func (h *ContourHandler) UpdateContourHandler(c *gin.Context) {
	id, err := parseUUID(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		IsActive    *bool  `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	contour, err := h.contourService.GetContour(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "contour not found"})
		return
	}

	if req.Name != "" {
		contour.Name = req.Name
	}
	if req.Description != "" {
		contour.Description = req.Description
	}
	if req.IsActive != nil {
		contour.IsActive = *req.IsActive
	}

	if err := h.contourService.UpdateContour(c.Request.Context(), contour); err != nil {
		h.logger.Error("UpdateContour failed", zap.Error(err), zap.String("id", id.String()))
		body := gin.H{"error": "failed to update contour"}
		if debugErrors {
			body["details"] = err.Error()
		}
		c.JSON(http.StatusInternalServerError, body)
		return
	}

	c.JSON(http.StatusOK, contourToResponse(contour))
}

// DeleteContourHandler handles DELETE /api/v1/admin/contours/:id
func (h *ContourHandler) DeleteContourHandler(c *gin.Context) {
	id, err := parseUUID(c, "id")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	if err := h.contourService.DeleteContour(c.Request.Context(), id); err != nil {
		switch {
		case errors.Is(err, domain.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "contour not found"})
		default:
			h.logger.Error("DeleteContour failed", zap.Error(err), zap.String("id", id.String()))
			body := gin.H{"error": "failed to delete contour"}
			if debugErrors {
				body["details"] = err.Error()
			}
			c.JSON(http.StatusInternalServerError, body)
		}
		return
	}

	c.Status(http.StatusNoContent)
}

// ExportHandler handles key export endpoints
type ExportHandler struct {
	keyService *service.KeyService
	logger     *zap.Logger
}

func NewExportHandler(keyService *service.KeyService, logger *zap.Logger) *ExportHandler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &ExportHandler{keyService: keyService, logger: logger}
}

// GetContourKeysExportHandler handles GET /api/v1/contours/:contourId/keys
// Query param: format=json (default) | authorized_keys
func (h *ExportHandler) GetContourKeysExportHandler(c *gin.Context) {
	contourID, err := parseUUID(c, "contourId")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid contour id"})
		return
	}

	format := c.DefaultQuery("format", "json")

	keys, err := h.keyService.GetContourKeys(c.Request.Context(), contourID)
	if err != nil {
		h.logger.Error("GetContourKeys failed",
			zap.Error(err),
			zap.String("contour_id", contourID.String()),
		)
		c.JSON(http.StatusInternalServerError, internalError(err))
		return
	}

	switch format {
	case "authorized_keys":
		c.Header("Content-Type", "text/plain; charset=utf-8")
		for _, k := range keys {
			if _, writeErr := c.Writer.WriteString(k.PublicKey + "\n"); writeErr != nil {
				return
			}
		}
	default:
		response := make([]gin.H, len(keys))
		for i, k := range keys {
			response[i] = gin.H{
				"id":          k.ID.String(),
				"contour_id":  k.ContourID.String(),
				"username":    k.Username,
				"public_key":  k.PublicKey,
				"name":        k.Name,
				"fingerprint": k.Fingerprint,
				"uploaded_at": k.CreatedAt,
			}
		}
		c.JSON(http.StatusOK, gin.H{"keys": response})
	}
}

// --- helpers ---

func parseUUID(c *gin.Context, param string) (uuid.UUID, error) {
	return uuid.Parse(c.Param(param))
}

// mustGetUser retrieves the authenticated user from context.
// Returns nil and writes 401 if not present.
func mustGetUser(c *gin.Context) *domain.User {
	user, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		c.Abort()
		return nil
	}
	return user.(*domain.User)
}

// getIsAdmin retrieves the isAdmin flag from context (defaults to false).
func getIsAdmin(c *gin.Context) bool {
	isAdmin, exists := c.Get("isAdmin")
	if !exists {
		return false
	}
	v, ok := isAdmin.(bool)
	return ok && v
}

// contourToResponse converts a domain.Contour to a gin.H map
func contourToResponse(ct *domain.Contour) gin.H {
	return gin.H{
		"id":          ct.ID.String(),
		"name":        ct.Name,
		"description": ct.Description,
		"created_by":  ct.CreatedBy,
		"is_active":   ct.IsActive,
		"created_at":  ct.CreatedAt,
	}
}
