package provider

import "context"

type Request struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Provider — интерфейс, который должны реализовать все LLM
type Provider interface {
	// Name возвращает имя провайдера (openai, kimi, mock, etc)
	Name() string
	// Chat отправляет запрос и возвращает ответ
	Chat(ctx context.Context, req *Request) (*Response, error)
	// StreamChat для стриминга (пока можно оставить заглушку)
	StreamChat(ctx context.Context, req *Request) (<-chan Chunk, error)
}

type Response struct {
	Content string
	Usage   Usage
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
}

type Chunk struct {
	Content string
	Done    bool
}
