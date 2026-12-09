package provider

import "context"

// MockProvider возвращает эхо последнего сообщения пользователя:
// так на дымовых тестах видно, что guardrails действительно отработали.
type MockProvider struct{}

func (m *MockProvider) Name() string { return "mock" }

func (m *MockProvider) Chat(_ context.Context, req *Request) (*Response, error) {
	last := ""
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			last = req.Messages[i].Content
			break
		}
	}
	return &Response{
		Content: "[mock] ответ. Эхо последнего сообщения: " + last,
		Usage:   Usage{PromptTokens: 10, CompletionTokens: 20},
	}, nil
}

func (m *MockProvider) StreamChat(_ context.Context, _ *Request) (<-chan Chunk, error) {
	ch := make(chan Chunk)
	close(ch)
	return ch, nil
}
