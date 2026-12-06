package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type TaskHandler struct {
	taskManager TaskManager
}

func NewTaskHandler(taskManager TaskManager) *TaskHandler {
	return &TaskHandler{taskManager: taskManager}
}

func (h *TaskHandler) CreateTodayTasks(c *gin.Context) {
	if _, err := h.taskManager.CreateTodayTasks(c.Request.Context()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to create tasks",
			"details": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Tasks created successfully"})
}
