package guardrails

import (
	"context"
	"errors"
)

// ErrBlocked — сигнал блокирующего фильтра: запрос не пропускаем.
// В будущих фазах сюда лягут детекция промпт-инъекций и политики.
var ErrBlocked = errors.New("guardrails: запрос заблокирован")

// Filter — интерфейс для любого фильтра
type Filter interface {
	Name() string
	// Process принимает текст, возвращает очищенный текст и флаг (было ли изменение)
	Process(ctx context.Context, text string) (string, bool, error)
}

// Pipeline — цепочка фильтров
type Pipeline struct {
	filters []Filter
}

func NewPipeline(filters ...Filter) *Pipeline {
	return &Pipeline{filters: filters}
}

func (p *Pipeline) Process(ctx context.Context, text string) (string, error) {
	current := text
	for _, f := range p.filters {
		out, _, err := f.Process(ctx, current)
		if err != nil {
			return "", err // например, если сработал блокирующий фильтр
		}
		current = out
	}
	return current, nil
}
