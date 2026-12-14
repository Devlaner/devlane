package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Devlaner/devlane/api/internal/middleware"
	"github.com/Devlaner/devlane/api/internal/service"
	"github.com/Devlaner/devlane/api/internal/store"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// CycleHandler serves cycles (sprints) for a project.
type CycleHandler struct {
	Cycle *service.CycleService
}

func parseOptionalTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	// Try RFC3339 first (full timestamp), then date-only YYYY-MM-DD
	t, err := time.Parse(time.RFC3339, s)
	if err == nil {
		return &t
	}
	t, err = time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

// List returns cycles for the project.
// GET /api/workspaces/:slug/projects/:projectId/cycles/
func (h *CycleHandler) List(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	list, err := h.Cycle.List(c.Request.Context(), slug, projectID, user.ID)
	if err != nil {
		if err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list cycles"})
		return
	}
	c.JSON(http.StatusOK, list)
}

// CyclesProgress returns, per cycle in the project, issue counts grouped by
// state group (plus a total), keyed by cycle id.
// GET /api/workspaces/:slug/projects/:projectId/cycles-progress/
func (h *CycleHandler) CyclesProgress(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	prog, err := h.Cycle.ProgressBulk(c.Request.Context(), slug, projectID, user.ID)
	if err != nil {
		if err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load cycle progress"})
		return
	}
	if prog == nil {
		c.JSON(http.StatusOK, gin.H{})
		return
	}
	c.JSON(http.StatusOK, prog)
}

// Create creates a cycle.
// POST /api/workspaces/:slug/projects/:projectId/cycles/
func (h *CycleHandler) Create(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	var body struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		StartDate   string `json:"start_date"`
		EndDate     string `json:"end_date"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "detail": err.Error()})
		return
	}
	cy, err := h.Cycle.Create(c.Request.Context(), slug, projectID, user.ID, body.Name, body.Description, parseOptionalTime(body.StartDate), parseOptionalTime(body.EndDate))
	if err != nil {
		if err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		if err == service.ErrInvalidCycleDates {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create cycle"})
		return
	}
	c.JSON(http.StatusCreated, cy)
}

// Get returns a cycle by id.
// GET /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/
func (h *CycleHandler) Get(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	cy, err := h.Cycle.Get(c.Request.Context(), slug, projectID, cycleID, user.ID)
	if err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get cycle"})
		return
	}
	c.JSON(http.StatusOK, cy)
}

// Update updates a cycle.
// PATCH /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/
func (h *CycleHandler) Update(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	var body struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Status      string          `json:"status"`
		StartDate   json.RawMessage `json:"start_date"`
		EndDate     json.RawMessage `json:"end_date"`
	}
	// An empty PATCH body is allowed (a no-op patch); other parse errors are not.
	if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "detail": err.Error()})
		return
	}
	startDateSet, startDate, ok := parseUpdatableDate(body.StartDate)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid start_date"})
		return
	}
	endDateSet, endDate, ok := parseUpdatableDate(body.EndDate)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid end_date"})
		return
	}
	cy, err := h.Cycle.Update(c.Request.Context(), slug, projectID, cycleID, user.ID, body.Name, body.Description, body.Status, startDateSet, startDate, endDateSet, endDate)
	if err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		if err == service.ErrInvalidCycleDates {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, store.ErrCycleConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "The cycle changed. Refresh and try again."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update cycle"})
		return
	}
	c.JSON(http.StatusOK, cy)
}

// Delete deletes a cycle.
// DELETE /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/
func (h *CycleHandler) Delete(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	if err := h.Cycle.Delete(c.Request.Context(), slug, projectID, cycleID, user.ID); err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete cycle"})
		return
	}
	c.Status(http.StatusNoContent)
}

// ListIssues returns issue IDs linked to the cycle.
// GET /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/issues/
func (h *CycleHandler) ListIssues(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	ids, err := h.Cycle.ListCycleIssueIDs(c.Request.Context(), slug, projectID, cycleID, user.ID)
	if err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list cycle issues"})
		return
	}
	c.JSON(http.StatusOK, ids)
}

// AddIssue links an issue to the cycle.
// POST /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/issues/
func (h *CycleHandler) AddIssue(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	var body struct {
		IssueID uuid.UUID `json:"issue_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "detail": err.Error()})
		return
	}
	if err := h.Cycle.AddCycleIssue(c.Request.Context(), slug, projectID, cycleID, body.IssueID, user.ID); err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to link cycle issue"})
		return
	}
	c.Status(http.StatusNoContent)
}

// Progress returns a TProgressSnapshot for the cycle (burndown data).
// GET /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/progress/
// GET /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/cycle-progress/
func (h *CycleHandler) Progress(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	snap, err := h.Cycle.GetProgress(c.Request.Context(), slug, projectID, cycleID, user.ID)
	if err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get cycle progress"})
		return
	}
	c.JSON(http.StatusOK, snap)
}

// CompleteCycle marks a cycle completed and optionally transfers its incomplete
// work items to another cycle.
// POST /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/transfer-issues/
func (h *CycleHandler) CompleteCycle(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	var body struct {
		TargetCycleID string `json:"target_cycle_id"`
	}
	// An empty body is allowed: complete without transferring.
	if err := c.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request", "detail": err.Error()})
		return
	}
	var targetCycleID *uuid.UUID
	if body.TargetCycleID != "" {
		tid, err := uuid.Parse(body.TargetCycleID)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid target_cycle_id"})
			return
		}
		targetCycleID = &tid
	}
	cy, moved, err := h.Cycle.CompleteCycle(c.Request.Context(), slug, projectID, cycleID, targetCycleID, user.ID)
	if err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		if err == service.ErrInvalidTargetCycle {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid target cycle"})
			return
		}
		if errors.Is(err, store.ErrCycleConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "The cycle changed. Refresh and try again."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to complete cycle"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"cycle": cy, "transferred_count": moved})
}

// Analytics returns the distribution analytics for the cycle.
// GET /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/analytics
func (h *CycleHandler) Analytics(c *gin.Context) {
	// For now, analytics returns the same progress snapshot so the frontend
	// completion_chart renders. The ?type query param is accepted but ignored.
	h.Progress(c)
}

// RemoveIssue unlinks an issue from the cycle.
// DELETE /api/workspaces/:slug/projects/:projectId/cycles/:cycleId/issues/:issueId/
func (h *CycleHandler) RemoveIssue(c *gin.Context) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}
	slug := c.Param("slug")
	projectID, err := uuid.Parse(c.Param("projectId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project ID"})
		return
	}
	cycleID, err := uuid.Parse(c.Param("cycleId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid cycle ID"})
		return
	}
	issueID, err := uuid.Parse(c.Param("issueId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid issue ID"})
		return
	}
	if err := h.Cycle.RemoveCycleIssue(c.Request.Context(), slug, projectID, cycleID, issueID, user.ID); err != nil {
		if err == service.ErrCycleNotFound || err == service.ErrProjectForbidden || err == service.ErrProjectNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to unlink cycle issue"})
		return
	}
	c.Status(http.StatusNoContent)
}
