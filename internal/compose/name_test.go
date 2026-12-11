package compose

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectName(t *testing.T) {
	cases := []struct {
		label, folder, yaml, env, want string
	}{
		{"folder only", "My.App", "services: {}\n", "", "myapp"},
		{"top-level name", "database", "name: sqlserver\nservices: {}\n", "", "sqlserver"},
		{"quoted name with comment", "database", "name: \"SQL_Server\" # main db\nservices: {}\n", "", "sql_server"},
		{"plain name with comment", "database", "name: sqlserver # main db\n", "", "sqlserver"},
		{"indented name is a service field", "database", "services:\n  app:\n    name: other\n", "", "database"},
		{"env overrides name", "database", "name: sqlserver\n", "COMPOSE_PROJECT_NAME=fromenv\n", "fromenv"},
		{"variable from env", "database", "name: ${STACK}\n", "STACK='db-prod'\n", "db-prod"},
		{"variable default", "database", "name: ${STACK:-db}\n", "", "db"},
		{"unresolved variable", "database", "name: ${STACK}\n", "", "database"},
		{"leading dash dropped", "-x", "name: _Web\r\n", "", "web"},
	}
	for _, c := range cases {
		dir := filepath.Join(t.TempDir(), c.folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(c.yaml), 0o644)
		if c.env != "" {
			_ = os.WriteFile(filepath.Join(dir, ".env"), []byte(c.env), 0o644)
		}
		if got := ProjectName(dir, "compose.yaml"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}
