package guardrails

import (
	"context"
	"errors"
)

// Режимы работы пайплайна.
const (
	ModeLog   = "log"   // решения только фиксируются (shadow mode)
	ModeBlock = "block" // блокирующие фильтры реально останавливают запрос
)

// ErrBlocked — сигнал блокирующего фильтра: запрос не пропускаем.
var ErrBlocked = errors.New("guardrails: запрос заблокирован")

// Filter — интерфейс для любого фильтра
type Filter interface {
	Name() string
	// Process принимает текст, возвращает очищенный текст и флаг (было ли изменение)
	Process(ctx context.Context, text string) (string, bool, error)
}

// BlockingFilter — фильтр, который может блокировать запрос.
// Decide возвращает решение независимо от режима пайплайна:
// в режиме log оно только фиксируется, в block — превращается в BlockedError.
type BlockingFilter interface {
	Filter
	Decide(ctx context.Context, text string) (blocked bool, patterns []string)
}

// Pipeline — цепочка фильтров с режимом block/log.
type Pipeline struct {
	filters []Filter
	Mode    string
}

func NewPipeline(mode string, filters ...Filter) *Pipeline {
	if mode != ModeBlock {
		mode = ModeLog
	}
	return &Pipeline{filters: filters, Mode: mode}
}

func appliesTo(f Filter, role string) bool {
	if sf, ok := f.(ScopedFilter); ok {
		for _, r := range sf.Scope() {
			if r == role {
				return true
			}
		}
		return false
	}
	return true
}

// Process — совместимый вход: текст трактуется как user-сообщение.
func (p *Pipeline) Process(ctx context.Context, text string) (string, error) {
	out, _, err := p.ProcessMessage(ctx, "user", text)
	return out, err
}

// ProcessMessage — прогон одного сообщения с учётом роли.
// Возвращает очищенный текст, решение guardrails и ошибку.
// BlockedError возвращается только в режиме block; в режиме log
// срабатывания остаются в decision для аудита.
func (p *Pipeline) ProcessMessage(ctx context.Context, role, text string) (string, *Decision, error) {
	decision := &Decision{Mode: p.Mode}
	current := text
	for _, f := range p.filters {
		if !appliesTo(f, role) {
			continue
		}
		if bf, ok := f.(BlockingFilter); ok {
			blocked, patterns := bf.Decide(ctx, current)
			for _, pat := range patterns {
				decision.Detections = append(decision.Detections, Detection{Filter: f.Name(), Pattern: pat})
			}
			if blocked {
				decision.Blocked = true
			}
		}
		out, _, err := f.Process(ctx, current)
		if err != nil {
			return "", decision, err
		}
		current = out
	}
	if decision.Blocked && p.Mode == ModeBlock {
		name := "guardrails"
		for _, det := range decision.Detections {
			if det.Filter != "" {
				name = det.Filter
				break
			}
		}
		return "", decision, &BlockedError{FilterName: name, Reason: decision.Summary()}
	}
	return current, decision, nil
}
