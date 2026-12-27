package controller

import (
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"net/http"
)

func lookupWanTask(c *gin.Context) *wanTask {
	if !wanOrderAccess(c) {
		return nil
	}
	id := c.Param("task_id")
	if id == "" || len(id) > 160 {
		wanOrderError(c, 400, "invalid_task", "Invalid task ID")
		return nil
	}
	rows, keys, err := model.WanTasks(c.Request.Context(), c.GetInt("id"), c.GetInt("token_id"), id, 0, 1)
	if err != nil {
		wanOrderError(c, 503, "wan_task_unavailable", "Could not read the video task")
		return nil
	}
	if len(rows) != 1 || rows[0].TaskID != id {
		wanOrderError(c, 404, "task_not_found", "Task not found for this key")
		return nil
	}
	view := wanTaskView(&rows[0], keys[id])
	return &view
}
func WanLookup(c *gin.Context) {
	if task := lookupWanTask(c); task != nil {
		c.JSON(http.StatusOK, task)
	}
}
func WanContent(c *gin.Context) {
	task := lookupWanTask(c)
	if task == nil {
		return
	}
	if !task.Downloadable {
		wanOrderError(c, 409, "task_not_ready", "Video is not ready to download")
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Disposition", "attachment; filename=\"happywan.mp4\"")
	VideoProxy(c)
}
