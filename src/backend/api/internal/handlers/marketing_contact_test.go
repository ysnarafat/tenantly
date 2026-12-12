package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

type inquiryCapture struct{ name, phone, topic, message string }

func (s *inquiryCapture) SendSalesInquiry(_ string, _ int, _, _, _, name, phone, topic, message string) error {
	s.name, s.phone, s.topic, s.message = name, phone, topic, message
	return nil
}

func TestContactInquiryForwardsDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sender := &inquiryCapture{}
	router := gin.New()
	router.POST("/inquiries", NewMarketingHandler(sender).SubmitInquiry)
	body := `{"email":"test@example.com","units":12,"intent":"demo","source":"direct","name":"Rahim","phone":"01700000000","topic":"support","message":"Need help"}`
	req := httptest.NewRequest(http.MethodPost, "/inquiries", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	if response.Code != http.StatusNoContent || sender.name != "Rahim" || sender.phone != "01700000000" || sender.topic != "support" || sender.message != "Need help" {
		t.Fatalf("unexpected response %d or captured inquiry: %+v", response.Code, sender)
	}
}
