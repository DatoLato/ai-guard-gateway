package server

import (
	"time"

	"ai-guard-gateway/internal/config"
	"ai-guard-gateway/internal/guardrails"
	"ai-guard-gateway/internal/server/delivery/http"
	"ai-guard-gateway/internal/server/service"
	"ai-guard-gateway/pkg/audit"
	"ai-guard-gateway/pkg/provider"

	"github.com/gin-gonic/gin"
)

type Module struct {
	handler *http.Handler
	service *service.ChatService
}

func New(r *gin.Engine, p provider.Provider, auditStore *audit.Store, cfg *config.Config) (*Module, error) {
	// Собираем guardrails-пайплайн: PII-маскирование + эвристика промпт-инъекций.
	// Инъекционный фильтр сканирует только user-сообщения; режим и порог — конфиг.
	// Если задан INJECTION_CLASSIFIER_URL — подключаем ML-скорер (fail-open).
	piiFilter := guardrails.NewPIIFilter()
	var injOpts []guardrails.FilterOption
	if cfg.InjectionClassifierURL != "" {
		oracle := guardrails.NewMLOracle(
			cfg.InjectionClassifierURL,
			time.Duration(cfg.InjectionMLTimeoutMs)*time.Millisecond,
		)
		injOpts = append(injOpts, guardrails.WithOracle(oracle, cfg.InjectionMLBlock))
	}
	injectionFilter := guardrails.NewInjectionFilter(cfg.InjectionThreshold, injOpts...)
	pipeline := guardrails.NewPipeline(cfg.GuardrailsMode, piiFilter, injectionFilter)

	// Собираем сервис
	chatService := service.NewChatService(pipeline, p)

	// Собираем handler
	handler := http.NewHandler(chatService, auditStore)
	http.RegisterRouter(r, handler)

	return &Module{service: chatService, handler: handler}, nil
}
