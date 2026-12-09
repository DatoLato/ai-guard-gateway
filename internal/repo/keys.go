// Package repo — репозитории доступа к данным. Запросы собираются через go-jet
// (типизированный SQL-билдер), без ручных строк с плейсхолдерами.
package repo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	pg "github.com/go-jet/jet/v2/postgres"
)

var ErrKeyNotFound = errors.New("repo: ключ не найден или отключён")

// APIKey — клиентский ключ шлюза.
type APIKey struct {
	ID   string `sql:"id"`
	Name string `sql:"name"`
}

// KeysRepository — доступ к таблице api_keys.
type KeysRepository struct{ db *sql.DB }

func NewKeys(db *sql.DB) *KeysRepository { return &KeysRepository{db: db} }

// Определение таблицы и колонок вручную (эквивалент jet-генерации,
// но без запуска генератора — схема маленькая и стабильная).
var apiKeysTable = pg.NewTable("", "api_keys", "")

var (
	apiKeysID      = pg.StringColumn("id")
	apiKeysKeyHash = pg.StringColumn("key_hash")
	apiKeysName    = pg.StringColumn("name")
	apiKeysEnabled = pg.BoolColumn("enabled")
)

// buildSelect — типизированный SELECT из api_keys.
func buildSelect(keyHash string) pg.SelectStatement {
	return pg.SELECT(apiKeysID, apiKeysName).
		FROM(apiKeysTable).
		WHERE(pg.AND(
			apiKeysKeyHash.EQ(pg.String(keyHash)),
			apiKeysEnabled.IS_TRUE(),
		))
}

// GetEnabledByHash возвращает включённый ключ по sha256-хешу.
func (r *KeysRepository) GetEnabledByHash(ctx context.Context, keyHash string) (*APIKey, error) {
	dest := []APIKey{}
	if err := buildSelect(keyHash).QueryContext(ctx, r.db, &dest); err != nil {
		return nil, fmt.Errorf("jet query api_keys: %w", err)
	}
	if len(dest) == 0 {
		return nil, ErrKeyNotFound
	}
	return &dest[0], nil
}
