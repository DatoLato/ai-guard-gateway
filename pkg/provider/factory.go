package provider

import "fmt"

// New собирает провайдера по имени из конфига.
// "openai" работает со всеми OpenAI-совместимыми API: OpenAI,
// Moonshot/Kimi, DeepSeek и др. — различие только в base URL.
func New(name, apiKey, baseURL string) (Provider, error) {
	switch name {
	case "mock":
		return &MockProvider{}, nil
	case "openai", "kimi", "moonshot":
		if apiKey == "" {
			return nil, fmt.Errorf("провайдер %q требует UPSTREAM_API_KEY", name)
		}
		return NewOpenAI(apiKey, baseURL), nil
	default:
		return nil, fmt.Errorf("неизвестный провайдер %q (доступны: mock, openai, kimi)", name)
	}
}
