package http

import (
	"errors"
	"net/http"
	"time"

	"ai-guard-gateway/internal/guardrails"
	"ai-guard-gateway/internal/middleware"
	"ai-guard-gateway/internal/server/delivery/http/api"
	"ai-guard-gateway/internal/server/service"
	"ai-guard-gateway/pkg/audit"
	"ai-guard-gateway/pkg/provider"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	chatService *service.ChatService
	audit       *audit.Store
}

func NewHandler(chatService *service.ChatService, auditStore *audit.Store) *Handler {
	return &Handler{chatService: chatService, audit: auditStore}
}

func (h *Handler) Chat(c *gin.Context) {
	start := time.Now()

	var req api.ChatCompletionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": gin.H{
				"message": "Invalid request body: " + err.Error(),
				"type":    "invalid_request_error",
			},
		})
		return
	}

	if req.Stream {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": gin.H{"message": "streaming is not implemented yet", "type": "not_implemented"},
		})
		return
	}

	// Преобразуем DTO в domain-запрос провайдера
	providerReq := &provider.Request{
		Model:    req.Model,
		Messages: make([]provider.Message, len(req.Messages)),
	}
	for i, m := range req.Messages {
		providerReq.Messages[i] = provider.Message{
			Role:    m.Role,
			Content: m.Content,
		}
	}

	resp, decision, err := h.chatService.ProcessAndChat(c.Request.Context(), providerReq)

	entry := audit.Entry{
		ApiKeyID:       middleware.KeyID(c),
		Path:           c.FullPath(),
		Model:          req.Model,
		StatusCode:     http.StatusOK,
		GuardrailsMode: guardrails.ModeLog,
	}
	if decision != nil {
		entry.GuardrailsMode = decision.Mode
		entry.BlockedReason = decision.Summary()
	}

	if err != nil {
		var blockedErr *guardrails.BlockedError
		if errors.As(err, &blockedErr) {
			entry.StatusCode = http.StatusBadRequest
			entry.Error = err.Error()
			h.audit.LogRequest(c.Request.Context(), entry)
			c.JSON(http.StatusBadRequest, gin.H{
				"error": gin.H{
					"message": "Request blocked by guardrails: " + blockedErr.Reason,
					"type":    "blocked",
					"filter":  blockedErr.FilterName,
				},
			})
			return
		}
		if errors.Is(err, guardrails.ErrBlocked) {
			// Блокировка без деталей — например, из кастомного фильтра.
			entry.StatusCode = http.StatusBadRequest
			entry.Error = err.Error()
			h.audit.LogRequest(c.Request.Context(), entry)
			c.JSON(http.StatusBadRequest, gin.H{
				"error": gin.H{"message": "Request blocked by guardrails", "type": "blocked"},
			})
			return
		}
		entry.StatusCode = http.StatusBadGateway
		entry.Error = err.Error()
		h.audit.LogRequest(c.Request.Context(), entry)
		c.JSON(http.StatusBadGateway, gin.H{
			"error": gin.H{
				"message": "Upstream error: " + err.Error(),
				"type":    "upstream_error",
			},
		})
		return
	}

	entry.PromptTokens = resp.Usage.PromptTokens
	entry.CompletionTokens = resp.Usage.CompletionTokens
	entry.DurationMs = time.Since(start).Milliseconds()
	h.audit.LogRequest(c.Request.Context(), entry)

	c.JSON(http.StatusOK, api.ChatCompletionResponse{
		ID:      "chatcmpl-mock",
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   req.Model,
		Choices: []api.Choice{
			{
				Index: 0,
				Message: api.Message{
					Role:    "assistant",
					Content: resp.Content,
				},
				FinishReason: "stop",
			},
		},
		Usage: api.Usage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.PromptTokens + resp.Usage.CompletionTokens,
		},
	})
}
