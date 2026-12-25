package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hiteshbandhu/hallmonitor/internal/model"
)

func TestSessionFileWaiting(t *testing.T) {
	dir := t.TempDir()
	body := `{"pid":4242,"sessionId":"abc","cwd":"/tmp/p","kind":"interactive","name":"refactor",
		"status":"waiting","waitingFor":"permission to run Bash","updatedAt":1790000000000,"statusUpdatedAt":1790000000000}`
	if err := os.WriteFile(filepath.Join(dir, "4242.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// A key file sitting next to it must be ignored.
	_ = os.WriteFile(filepath.Join(dir, "4242.deadbeef.key"), []byte("secret"), 0o600)

	files := readSessionFiles(dir)
	if len(files) != 1 {
		t.Fatalf("read %d files, want 1", len(files))
	}
	s := model.Session{Extra: map[string]string{}}
	applyFile(&s, files[4242])
	if s.Status != model.StatusWaiting {
		t.Errorf("status = %s, want waiting", s.Status)
	}
	if s.Extra["waiting_for"] != "permission to run Bash" {
		t.Errorf("waiting_for = %q", s.Extra["waiting_for"])
	}
}

func TestMapStatus(t *testing.T) {
	cases := map[[2]string]model.Status{
		{"busy", ""}:    model.StatusBusy,
		{"idle", ""}:    model.StatusIdle,
		{"waiting", ""}: model.StatusWaiting,
		{"", "blocked"}: model.StatusBlocked,
		{"", ""}:        model.StatusUnknown,
	}
	for in, want := range cases {
		if got := mapStatus(in[0], in[1]); got != want {
			t.Errorf("mapStatus(%q, %q) = %s, want %s", in[0], in[1], got, want)
		}
	}
}

func TestDerivedName(t *testing.T) {
	line := func(cwd, branch string) string {
		return `{"type":"user","cwd":"` + cwd + `","gitBranch":"` + branch + `","message":{"content":"hi"}}` + "\n"
	}
	cases := []struct {
		name, source, start, transcript, want string
	}{
		{"moved into a project", "derived", "/h/code", line("/h/code", "HEAD") + line("/h/code/app", "HEAD"), "app"},
		{"deep in a project", "derived", "/h/code", line("/h/code/app/.dev/x", "HEAD"), "app"},
		{"back in the start folder", "derived", "/h/code", line("/h/code/app", "HEAD") + line("/h/code", "HEAD"), "app"},
		{"on to another project", "derived", "/h/code", line("/h/code/app", "HEAD") + line("/h/code/web", "HEAD"), "web"},
		{"never moved", "derived", "/h/code", line("/h/code", "HEAD"), "code-1a"},
		{"subfolder of a repo", "derived", "/h/code", line("/h/code/src", "main"), "code-1a"},
		{"outside the start folder", "derived", "/h/code", line("/h/codex/app", "HEAD"), "code-1a"},
		{"hidden folder", "derived", "/h/code", line("/h/code/.cache/x", "HEAD"), "code-1a"},
		{"name you chose", "user", "/h/code", line("/h/code/app", "HEAD"), "code-1a"},
		{"no name source", "", "/h/code", line("/h/code/app", "HEAD"), "code-1a"},
		{"started in home", "derived", "HOME", line("HOME/code", "HEAD"), "code-1a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			start := strings.ReplaceAll(c.start, "HOME", home)
			dir := filepath.Join(home, ".claude", "projects", nonAlnum.ReplaceAllString(start, "-"))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			body := strings.ReplaceAll(c.transcript, "HOME", home)
			if err := os.WriteFile(filepath.Join(dir, "abc.jsonl"), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			s := model.Session{ID: "abc", CWD: start, Extra: map[string]string{}}
			applyFile(&s, sessionFile{Name: "code-1a", NameSource: c.source})
			enrich(home, &s)
			if s.Title != c.want {
				t.Errorf("title = %q, want %q", s.Title, c.want)
			}
		})
	}
}
