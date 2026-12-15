package compose

import "testing"

// The outputs are what docker compose 5.8.1 prints.
func TestExplain(t *testing.T) {
	const file = `services:
  db:
    image: a
  web:
    # image: old
    image: a
    ports: 80
    FILE_ROOTS: /x
    environment:
      - A: b
servicess:
`
	for _, c := range []struct {
		out, msg string
		line     int
	}{
		{"validating -: services.web.FILE_ROOTS false schema", `"FILE_ROOTS" is not allowed directly under services.web`, 8},
		{"validating -:  additional properties 'servicess' not allowed", `"servicess" is not allowed at the top level`, 11},
		{"validating -: services.web.ports must be a array", "services.web.ports must be a array", 7},
		{"yaml: line 6: did not find expected key\n", "did not find expected key", 6},
		{"failed to parse -: yaml: construct errors: line 1: line 4: mapping key \"image\" already defined at line 3", `mapping key "image" already defined at line 3`, 4},
		{"time=\"x\" level=warning msg=\"The X variable is not set.\"\nservice \"web\" refers to undefined volume foo: invalid compose project", `service "web" refers to undefined volume foo`, 4},
		{"error while interpolating services.web.image: required variable X is missing a value: need X", "error while interpolating services.web.image: required variable X is missing a value: need X", 6},
		{"services.web.environment.[0]: unexpected type map[string]interface {}", "services.web.environment.[0]: unexpected type map[string]interface {}", 9},
		{"invalid hostPort: abc", "invalid hostPort: abc", 0},
		{"", "docker compose rejected this file", 0},
	} {
		p := explain(c.out, file)
		if p.Message != c.msg || p.Line != c.line {
			t.Errorf("%q\n got %q line %d\nwant %q line %d", c.out, p.Message, p.Line, c.msg, c.line)
		}
	}
}
