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

// ProcessAndChat прогоняет сообщения через guardrails и вызывает провайдера.
// Решение guardrails возвращается отдельно: даже при ошибке блокировки
// (или в shadow-режиме) оно доступно вызывающему для аудита.
func (s *ChatService) ProcessAndChat(ctx context.Context, req *provider.Request) (*provider.Response, *guardrails.Decision, error) {
	agg := &guardrails.Decision{Mode: s.pipeline.Mode}
	for i, msg := range req.Messages {
		clean, d, err := s.pipeline.ProcessMessage(ctx, msg.Role, msg.Content)
		if err != nil {
			return nil, agg, err
		}
		agg.MergeMessage(d, i)
		req.Messages[i].Content = clean
	}
	resp, err := s.provider.Chat(ctx, req)
	return resp, agg, err
}
