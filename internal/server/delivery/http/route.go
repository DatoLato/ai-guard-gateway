package http

import "github.com/gin-gonic/gin"

func RegisterRouter(engine *gin.Engine, handler *Handler) {
	engine.POST("/v1/chat/completions", handler.Chat)
	// совместимость с вариантом без префикса /v1
	engine.POST("/chat/completions", handler.Chat)
}
