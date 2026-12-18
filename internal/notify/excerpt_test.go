package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExcerptHidesSecrets(t *testing.T) {
	for _, line := range []string{
		`MYSQL_ROOT_PASSWORD=hunter2`,
		`password: hunter2`,
		`DB_PASS='hunter2 with spaces'`,
		`{"user":"a","password":"hunter2 \" hunter2","x":1}`,
		`msg="{\"token\":\"hunter2\"}"`,
		`connect postgres://app:hunter2@db:5432/app`,
		`connect postgres://app:p@hunter2@db:5432/app`,
		`connect redis://:hunter2@cache:6379`,
		`GET /hook?api_key=hunter2 500`,
		`Authorization: Basic hunter2hunter2`,
		`sent header Bearer hunter2hunter2`,
		`run: server --admin-password hunter2 --port 80`,
		"\x1b[31mpass\x1b[0mword=hunter2",
		strings.Repeat("a", 190) + " secret=hunter2hunter2",
		`session eyJhbGciOiJI.hunter2hunter2.abc`,
		`bot 1234567890:AAhunter2hunter2hunter2hunter2hunter2`,
		`key ghp_hunter2hunter2hunter2`,
	} {
		got := Excerpt(line)
		if strings.Contains(got, "hunter2") || got == "" {
			t.Errorf("%q → %q", line, got)
		}
	}
}

func TestExcerptKeepsOrdinaryLines(t *testing.T) {
	for _, line := range []string{
		`password authentication failed for user "app"`,
		`panic: open /data/config.yml: no such file or directory`,
		`2026-12-18T22:10:00Z ERR listen tcp :8080: bind: address already in use`,
		`tests passed: 3, bypass: no`,
		`pulled sha256:4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945`,
		`see https://example.com:8443/docs@v2`,
	} {
		if got := Excerpt(line); got != line {
			t.Errorf("%q → %q", line, got)
		}
	}
}

func TestExcerptSize(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "line %d\r\n\n", i)
	}
	got := strings.Split(Excerpt(b.String()), "\n")
	if len(got) != excerptLines || got[0] != "line 21" || got[9] != "line 30" {
		t.Fatalf("got %q", got)
	}
	long := Excerpt(strings.Repeat(strings.Repeat("😀", 500)+"\n", 20))
	if n := utf16Len(long); n > excerptSize || n < excerptSize/2 {
		t.Fatalf("%d units", n)
	}
	if Excerpt("\n \n\x1b[0m\n") != "" {
		t.Fatal("blank log is not empty")
	}
}

func TestSendWithLog(t *testing.T) {
	var sent []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		sent = append(sent, body)
		if strings.Contains(body["text"].(string), "refuse me") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"description":"Bad Request"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()
	old := TelegramAPI
	TelegramAPI = srv.URL
	defer func() { TelegramAPI = old }()

	m := Message{Title: "🔴 web crashed", Detail: "Exit code 1", Log: "boom"}
	if err := SendMessage(context.Background(), "t", "1", m); err != nil {
		t.Fatal(err)
	}
	if sent[0]["text"] != "🔴 web crashed\nExit code 1\n\nboom" {
		t.Fatalf("text %q", sent[0]["text"])
	}
	// The emoji counts as two.
	e := sent[0]["entities"].([]any)[0].(map[string]any)
	if e["type"] != "pre" || e["offset"] != 28.0 || e["length"] != 4.0 {
		t.Fatalf("entity %v", e)
	}

	m.Log = "refuse me"
	if err := SendMessage(context.Background(), "t", "1", m); err != nil {
		t.Fatal(err)
	}
	if last := sent[len(sent)-1]; len(sent) != 3 || last["text"] != m.Text() || last["entities"] != nil {
		t.Fatalf("no plain message after a refusal: %v", sent)
	}
}
