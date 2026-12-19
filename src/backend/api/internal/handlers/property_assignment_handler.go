package handlers

import (
	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/services"
	"net/http"
	"strconv"
)

type PropertyAssignmentHandler struct {
	service *services.PropertyAssignmentService
}

func NewPropertyAssignmentHandler(service *services.PropertyAssignmentService) *PropertyAssignmentHandler {
	return &PropertyAssignmentHandler{service: service}
}
func (h *PropertyAssignmentHandler) List(c *gin.Context) {
	propertyID, err := strconv.Atoi(c.Param("id"))
	if err != nil || propertyID < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid property ID"})
		return
	}
	managers, err := h.service.List(propertyID, c.GetInt("org_id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Property not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"managers": managers})
}
func (h *PropertyAssignmentHandler) Set(c *gin.Context) {
	propertyID, err := strconv.Atoi(c.Param("id"))
	userID, userErr := strconv.Atoi(c.Param("user_id"))
	if err != nil || userErr != nil || propertyID < 1 || userID < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid property or manager ID"})
		return
	}
	if err := h.service.Set(propertyID, userID, c.GetInt("org_id"), c.GetInt("user_id"), c.Request.Method == http.MethodPut); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unable to update property assignment"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Property assignment updated"})
}
