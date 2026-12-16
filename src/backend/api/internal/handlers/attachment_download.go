package handlers

import (
	"context"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/ysnarafat/tenantly/internal/models"
)

type AttachmentOpener interface {
	Open(context.Context, string, int, int, int) (io.ReadCloser, *models.Attachment, error)
}

func streamAttachment(c *gin.Context, opener AttachmentOpener, kind string, parent, id int) {
	body, a, err := opener.Open(c.Request.Context(), kind, parent, id, c.GetInt("org_id"))
	if err != nil {
		respondError(c, http.StatusNotFound, "ATTACHMENT_UNAVAILABLE", "Attachment unavailable", err)
		return
	}
	defer body.Close()
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": a.Filename}))
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Length", strconv.FormatInt(a.FileSize, 10))
	c.DataFromReader(http.StatusOK, a.FileSize, a.ContentType, body, nil)
}
