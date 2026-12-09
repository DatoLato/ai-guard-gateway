package middleware

import (
	"net/http"
	"sync"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// RateLimit — per-key лимитер в памяти. Для нескольких реплик шлюза
// позже заменить на Redis или лимит на уровне БД.
func RateLimit(rps float64, burst int) gin.HandlerFunc {
	l := &rateLimiter{m: map[string]*rate.Limiter{}, r: rate.Limit(rps), b: burst}
	return func(c *gin.Context) {
		key := KeyID(c)
		if key == "" {
			c.Next()
			return
		}
		if !l.allow(key) {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": gin.H{"message": "Rate limit exceeded", "type": "rate_limit_error"},
			})
			return
		}
		c.Next()
	}
}

type rateLimiter struct {
	mu sync.Mutex
	m  map[string]*rate.Limiter
	r  rate.Limit
	b  int
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	lm, ok := l.m[key]
	if !ok {
		lm = rate.NewLimiter(l.r, l.b)
		l.m[key] = lm
	}
	l.mu.Unlock()
	return lm.Allow()
}
