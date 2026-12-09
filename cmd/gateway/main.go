package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ai-guard-gateway/internal/config"
	"ai-guard-gateway/internal/middleware"
	"ai-guard-gateway/internal/migrations"
	"ai-guard-gateway/internal/repo"
	"ai-guard-gateway/internal/server"
	"ai-guard-gateway/pkg/audit"
	"ai-guard-gateway/pkg/provider"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	// Аудит: с БД или в stdout. Схему создаёт мигратор.
	var auditStore *audit.Store
	if cfg.DatabaseURL != "" {
		s, err := audit.New(cfg.DatabaseURL)
		if err != nil {
			log.Printf("ВНИМАНИЕ: БД недоступна (%v) — аудит уходит в stdout", err)
		} else {
			if err := migrations.Apply(context.Background(), s.DB()); err != nil {
				log.Fatalf("миграции: %v", err)
			}
			auditStore = s
		}
	}

	// Провайдер: mock | openai | kimi (OpenAI-совместимые API)
	prov, err := provider.New(cfg.ProviderName, cfg.UpstreamAPIKey, cfg.UpstreamBaseURL)
	if err != nil {
		log.Fatalf("провайдер: %v", err)
	}
	log.Printf("провайдер: %s (%s)", prov.Name(), cfg.UpstreamBaseURL)

	// Аутентификация
	var authMW gin.HandlerFunc
	if auditStore != nil && cfg.AuthMode == "db" {
		keysRepo := repo.NewKeys(auditStore.DB())
		authMW = middleware.FromDB(keysRepo)
		log.Print("аутентификация: таблица api_keys (mode=db, репозиторий go-jet)")
	} else {
		authMW, err = middleware.FromStatic(cfg.StaticKeys)
		if err != nil {
			log.Fatalf("аутентификация: %v (задайте API_KEYS=key1,key2)", err)
		}
		log.Printf("аутентификация: статические ключи из API_KEYS (%d шт.)", len(cfg.StaticKeys))
	}
	r.Use(authMW, middleware.RateLimit(cfg.RateLimitRPS, cfg.RateLimitBurst))

	if _, err := server.New(r, prov, auditStore, &cfg); err != nil {
		log.Fatalf("инициализация сервера: %v", err)
	}

	srv := &http.Server{Addr: cfg.ListenAddr, Handler: r, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("шлюз слушает %s | провайдер=%s | auth=%s | rate=%.2f rps/burst=%d | guardrails=%s",
			cfg.ListenAddr, prov.Name(), cfg.AuthMode, cfg.RateLimitRPS, cfg.RateLimitBurst, cfg.GuardrailsMode)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("сервер упал: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	_ = auditStore.Close()
	log.Print("шлюз остановлен")
}
