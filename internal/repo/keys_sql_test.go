package repo

import (
	"strings"
	"testing"
)

// Проверяет, что jet собирает ожидаемый SQL и не тянет соединение с БД.
func TestBuildSelectSQL(t *testing.T) {
	sqlText := buildSelect("abc123").DebugSql()
	for _, want := range []string{
		`SELECT id AS "id",`,
		`name AS "name"`,
		`FROM api_keys`,
		`key_hash = 'abc123'::text`,
		`AND enabled IS TRUE`,
	} {
		if !strings.Contains(sqlText, want) {
			t.Errorf("в SQL нет фрагмента %q\nSQL:\n%s", want, sqlText)
		}
	}
}
