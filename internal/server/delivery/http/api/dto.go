package api

// ChatCompletionRequest — входящий запрос, поля соответствуют OpenAI API
type ChatCompletionRequest struct {
	Model    string    `json:"model" binding:"required"`
	Messages []Message `json:"messages" binding:"required,min=1"`
	Stream   bool      `json:"stream,omitempty"`
}

type Message struct {
	Role    string `json:"role" binding:"required,oneof=user system assistant"`
	Content string `json:"content" binding:"required"`
}

// ChatCompletionResponse — ответ в формате, максимально близком к OpenAI
type ChatCompletionResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}

type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}
