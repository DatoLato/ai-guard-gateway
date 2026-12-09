// Package audit — аудит запросов. Схему создаёт пакет migrations;
// здесь только запись метаданных (без содержимого промптов) в PostgreSQL,
// либо одна JSON-строка в stdout, если БД не настроена.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"

	_ "github.com/lib/pq"
)

type Entry struct {
	ApiKeyID         string
	Path             string
	Model            string
	StatusCode       int
	PromptTokens     int
	CompletionTokens int
	DurationMs       int64
	Error            string
}

type Store struct{ db *sql.DB }

func New(dsn string) (*Store, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) LogRequest(ctx context.Context, e Entry) {
	if s == nil || s.db == nil {
		if b, err := json.Marshal(map[string]any{
			"key": e.ApiKeyID, "path": e.Path, "model": e.Model, "status": e.StatusCode,
			"prompt_tokens": e.PromptTokens, "completion_tokens": e.CompletionTokens,
			"duration_ms": e.DurationMs, "error": e.Error,
		}); err == nil {
			log.Println(string(b))
		}
		return
	}
	var keyID any
	if e.ApiKeyID != "" {
		keyID = e.ApiKeyID
	}
	var errText any
	if e.Error != "" {
		errText = e.Error
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO request_logs
		(api_key_id, path, model, status_code, prompt_tokens, completion_tokens, duration_ms, error)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		keyID, e.Path, e.Model, e.StatusCode,
		e.PromptTokens, e.CompletionTokens, e.DurationMs, errText)
	if err != nil {
		log.Printf("не удалось записать лог запроса: %v", err)
	}
}
