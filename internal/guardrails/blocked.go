package guardrails

import "fmt"

// BlockedError — ошибка блокирующего фильтра: запрос пропущен не будет.
type BlockedError struct {
	FilterName string
	Reason     string
}

func (e *BlockedError) Error() string {
	if e == nil {
		return ErrBlocked.Error()
	}
	return fmt.Sprintf("guardrails: запрос заблокирован фильтром %q: %s", e.FilterName, e.Reason)
}

// Unwrap позволяет проверять через errors.Is(err, guardrails.ErrBlocked)
// и доставать детали через errors.As(err, &blockedErr).
func (e *BlockedError) Unwrap() error { return ErrBlocked }
