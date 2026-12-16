package handlers

import (
	"bytes"
	"context"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/ysnarafat/tenantly/internal/interfaces"
	"github.com/ysnarafat/tenantly/internal/models"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

type catalogHandlerStub struct {
	interfaces.AttachmentCatalogServiceInterface
	parentErr error
	received  []byte
	spooled   bool
}

func (s *catalogHandlerStub) ValidateParent(context.Context, string, int, int) error {
	return s.parentErr
}
func (s *catalogHandlerStub) UploadReader(ctx context.Context, kind string, parent int, name string, body io.ReadSeeker, size int64, user int, key string) (*models.Attachment, error) {
	_, s.spooled = body.(interface{ Name() string })
	var err error
	s.received, err = io.ReadAll(body)
	return &models.Attachment{ID: 9, Filename: name, FileSize: size, ContentType: "application/pdf"}, err
}
func (s *catalogHandlerStub) Open(ctx context.Context, kind string, parent, id, org int) (io.ReadCloser, *models.Attachment, error) {
	return io.NopCloser(bytes.NewReader([]byte("%PDF-1.4"))), &models.Attachment{Filename: "agreement.pdf", ContentType: "application/pdf", FileSize: 8}, nil
}
func TestAttachmentHandlerSpoolsAndScopesUpload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, denied := range []bool{false, true} {
		stub := &catalogHandlerStub{}
		if denied {
			stub.parentErr = models.ErrAttachmentNotFound
		}
		handler := NewAttachmentHandler(stub, nil)
		router := gin.New()
		router.POST("/tenants/:id/attachments", func(c *gin.Context) { c.Set("org_id", 2); c.Set("user_id", 4); c.Next() }, handler.Upload("tenant", "id"))
		payload := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("large document"), 20000)...)
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("file", "agreement.pdf")
		require.NoError(t, err)
		_, err = file.Write(payload)
		require.NoError(t, err)
		require.NoError(t, writer.Close())
		request := httptest.NewRequest(http.MethodPost, "/tenants/3/attachments", &body)
		request.Header.Set("Content-Type", writer.FormDataContentType())
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if denied {
			require.Equal(t, 404, response.Code)
			require.Empty(t, stub.received)
		} else {
			require.Equal(t, 201, response.Code)
			require.Equal(t, payload, stub.received)
			require.True(t, stub.spooled, "large uploads must use a temporary file")
		}
	}
}
func TestAttachmentHandlerPrivateDownloadHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler := NewAttachmentHandler(&catalogHandlerStub{}, nil)
	router := gin.New()
	router.GET("/tenants/:id/attachments/:attachmentId", func(c *gin.Context) { c.Set("org_id", 2); c.Next() }, handler.Download("tenant", "id"))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/tenants/3/attachments/9", nil))
	require.Equal(t, 200, response.Code)
	require.Equal(t, "private, no-store", response.Header().Get("Cache-Control"))
	require.Equal(t, "nosniff", response.Header().Get("X-Content-Type-Options"))
	require.Contains(t, response.Header().Get("Content-Disposition"), "attachment;")
	require.Contains(t, response.Header().Get("Content-Security-Policy"), "sandbox")
}
