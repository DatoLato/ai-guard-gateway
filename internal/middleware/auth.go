// Package middleware — аутентификация и лимитирование для gin.
// В БД хранится только sha256-хеш ключа, сам ключ никогда не попадает в базу.
package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ai-guard-gateway/internal/repo"

	"github.com/gin-gonic/gin"
)

type KeyInfo struct {
	ID   string
	Name string
}

const (
	ctxKeyID   = "gateway.key_id"
	ctxKeyName = "gateway.key_name"
)

func Hash(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

func extract(c *gin.Context) (string, bool) {
	if h := c.GetHeader("X-API-Key"); h != "" {
		return h, true
	}
	if a := c.GetHeader("Authorization"); strings.HasPrefix(a, "Bearer ") {
		return strings.TrimPrefix(a, "Bearer "), true
	}
	return "", false
}

func abortUnauthorized(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
		"error": gin.H{"message": msg, "type": "invalid_request_error"},
	})
}

func KeyID(c *gin.Context) string { return c.GetString(ctxKeyID) }

// FromStatic — ключи из переменной окружения, для локальной разработки.
func FromStatic(raw []string) (gin.HandlerFunc, error) {
	if len(raw) == 0 {
		return nil, errors.New("не задано ни одного ключа в API_KEYS")
	}
	hashes := make(map[string]KeyInfo, len(raw))
	for i, k := range raw {
		id := fmt.Sprintf("static-%d", i+1)
		hashes[Hash(k)] = KeyInfo{ID: id, Name: "static-key-" + strconv.Itoa(i+1)}
	}
	return func(c *gin.Context) {
		key, ok := extract(c)
		if !ok {
			abortUnauthorized(c, "Missing API key")
			return
		}
		ki, ok := hashes[Hash(key)]
		if !ok {
			abortUnauthorized(c, "Invalid API key")
			return
		}
		c.Set(ctxKeyID, ki.ID)
		c.Set(ctxKeyName, ki.Name)
		c.Next()
	}, nil
}

// KeyLookup — минимальный контракт middleware, реализуется репозиторием.
type KeyLookup interface {
	GetEnabledByHash(ctx context.Context, keyHash string) (*repo.APIKey, error)
}

// FromDB — ключи из таблицы api_keys через репозиторий.
func FromDB(lookup KeyLookup) gin.HandlerFunc {
	return func(c *gin.Context) {
		key, ok := extract(c)
		if !ok {
			abortUnauthorized(c, "Missing API key")
			return
		}
		ak, err := lookup.GetEnabledByHash(c.Request.Context(), Hash(key))
		if errors.Is(err, repo.ErrKeyNotFound) {
			abortUnauthorized(c, "Invalid API key")
			return
		}
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"error": gin.H{"message": "auth backend error", "type": "api_error"},
			})
			return
		}
		c.Set(ctxKeyID, ak.ID)
		c.Set(ctxKeyName, ak.Name)
		c.Next()
	}
}
