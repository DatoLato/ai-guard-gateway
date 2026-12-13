package guardrails

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// ErrOracleDown — скорер недоступен или circuit breaker открыт.
// Фильтр обязан трактовать это как fail-open: эвристики продолжают работать.
var ErrOracleDown = errors.New("guardrails: ml-скорер недоступен")

// mlResponse — контракт сайдкара: POST {"text": "..."} -> {"score": 0..1}.
type mlResponse struct {
	Score  float64 `json:"score"`
	Model  string  `json:"model"`
	Mode   string  `json:"mode"`
	Window int     `json:"windows"`
}

// MLOracle — HTTP-клиент ML-сайдкара (classifier/ в репозитории)
// с простым circuit breaker: после подряд неудач он открывается
// на cooldown, чтобы не молотить мёртвый сервис на каждый запрос.
type MLOracle struct {
	url    string
	client *http.Client

	mu        sync.Mutex
	failures  int
	openUntil time.Time
}

const (
	breakerThreshold = 5 // подряд неудач до открытия
	breakerCooldown  = 30 * time.Second
)

func NewMLOracle(url string, timeout time.Duration) *MLOracle {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &MLOracle{
		url:    url,
		client: &http.Client{Timeout: timeout},
	}
}

// Score возвращает вероятность инъекции 0..1. Ошибка — сигнал fail-open.
func (o *MLOracle) Score(ctx context.Context, text string) (float64, error) {
	o.mu.Lock()
	if time.Now().Before(o.openUntil) {
		o.mu.Unlock()
		return 0, ErrOracleDown
	}
	o.mu.Unlock()

	payload, _ := json.Marshal(map[string]string{"text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(payload))
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrOracleDown, err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		o.recordFailure()
		return 0, fmt.Errorf("%w: %v", ErrOracleDown, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		o.recordFailure()
		return 0, fmt.Errorf("%w: статус %d", ErrOracleDown, resp.StatusCode)
	}

	var out mlResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		o.recordFailure()
		return 0, fmt.Errorf("%w: разбор ответа: %v", ErrOracleDown, err)
	}

	o.mu.Lock()
	o.failures = 0
	o.mu.Unlock()

	if out.Score < 0 {
		out.Score = 0
	}
	if out.Score > 1 {
		out.Score = 1
	}
	return out.Score, nil
}

func (o *MLOracle) recordFailure() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.failures++
	if o.failures >= breakerThreshold {
		o.openUntil = time.Now().Add(breakerCooldown)
	}
}
