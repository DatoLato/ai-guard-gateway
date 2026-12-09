package service

import (
	"context"

	"ai-guard-gateway/internal/guardrails"
	"ai-guard-gateway/pkg/provider"
)

type ChatService struct {
	pipeline *guardrails.Pipeline
	provider provider.Provider
}

func NewChatService(pipeline *guardrails.Pipeline, provider provider.Provider) *ChatService {
	return &ChatService{pipeline: pipeline, provider: provider}
}

func (s *ChatService) ProcessAndChat(ctx context.Context, req *provider.Request) (*provider.Response, error) {
	// 1. Прогон через guardrails
	for i, msg := range req.Messages {
		if msg.Role == "user" || msg.Role == "system" {
			cleanText, err := s.pipeline.Process(ctx, msg.Content)
			if err != nil {
				return nil, err
			}
			req.Messages[i].Content = cleanText
		}
	}

	// 2. Вызов провайдера
	return s.provider.Chat(ctx, req)
}
