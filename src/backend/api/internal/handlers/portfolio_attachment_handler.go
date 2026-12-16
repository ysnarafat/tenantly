package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// PortfolioAttachmentUploadUnavailable reserves the upload contract until storage is implemented.
func PortfolioAttachmentUploadUnavailable(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"message": "Attachment uploads are not available yet"})
}
