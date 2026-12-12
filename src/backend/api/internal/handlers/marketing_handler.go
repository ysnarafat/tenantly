package handlers

import (
	"log/slog"
	"net/http"
	"net/mail"
	"strings"

	"github.com/gin-gonic/gin"
)

type salesInquirySender interface {
	SendSalesInquiry(email string, units int, intent, plan, source, name, phone, topic, message string) error
}

type MarketingHandler struct {
	sender salesInquirySender
}

func NewMarketingHandler(sender salesInquirySender) *MarketingHandler {
	return &MarketingHandler{sender: sender}
}

type marketingEvent struct {
	Event  string `json:"event" binding:"required,oneof=homepage_visit demo_start"`
	Source string `json:"source" binding:"required,oneof=direct search social referral email paid campaign"`
}

type salesInquiry struct {
	Name    string `json:"name" binding:"max=120"`
	Phone   string `json:"phone" binding:"max=40"`
	Topic   string `json:"topic" binding:"max=120"`
	Message string `json:"message" binding:"max=2000"`
	Email   string `json:"email" binding:"required,max=254"`
	Units   int    `json:"units" binding:"required,min=1,max=1000000"`
	Intent  string `json:"intent" binding:"required,oneof=demo pricing"`
	Plan    string `json:"plan" binding:"omitempty,oneof=basic professional enterprise"`
	Source  string `json:"source" binding:"required,oneof=direct search social referral email paid campaign"`
}

func (h *MarketingHandler) RecordEvent(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	var event marketingEvent
	if err := c.ShouldBindJSON(&event); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_MARKETING_EVENT"})
		return
	}
	slog.Info("marketing funnel", "event", event.Event, "source", event.Source)
	c.Status(http.StatusNoContent)
}

func (h *MarketingHandler) SubmitInquiry(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var inquiry salesInquiry
	if err := c.ShouldBindJSON(&inquiry); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_INQUIRY"})
		return
	}

	email := strings.TrimSpace(inquiry.Email)
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || strings.ContainsAny(email, "\r\n") {
		c.JSON(http.StatusBadRequest, gin.H{"code": "INVALID_INQUIRY"})
		return
	}
	if err := h.sender.SendSalesInquiry(email, inquiry.Units, inquiry.Intent, inquiry.Plan, inquiry.Source, inquiry.Name, inquiry.Phone, inquiry.Topic, inquiry.Message); err != nil {
		slog.Error("sales inquiry email delivery failed")
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "INQUIRY_UNAVAILABLE"})
		return
	}

	slog.Info("marketing funnel", "event", "inquiry_completed", "source", inquiry.Source, "intent", inquiry.Intent, "plan", inquiry.Plan)
	c.Status(http.StatusNoContent)
}
