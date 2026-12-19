package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/skills"
)

func skillAction(t *testing.T, out string) string {
	t.Helper()
	var r SkillResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("bad JSON %q", out)
	}
	return r.Action
}

func TestSkillInstallLifecycle(t *testing.T) {
	isolate(t)
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	p := filepath.Join(home, "skills", skills.Name, "SKILL.md")

	out, stderr, code := run(t, "skill", "install", "--json")
	if code != 0 || skillAction(t, out) != "installed" {
		t.Fatalf("install: %d %s %s", code, out, stderr)
	}
	got, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(got), "---\nname: microsoft-todo\n") || !strings.Contains(string(got), skillMarker) {
		t.Errorf("installed file:\n%s", got)
	}

	out, _, _ = run(t, "skill", "install", "--json")
	if skillAction(t, out) != "unchanged" {
		t.Errorf("reinstall: %s", out)
	}

	// An older install by todo is updated in place.
	os.WriteFile(p, []byte("old\n"+skillMarker+"\n"), 0o644)
	out, _, _ = run(t, "skill", "install", "--json")
	if skillAction(t, out) != "updated" {
		t.Errorf("update: %s", out)
	}

	out, _, _ = run(t, "skill", "uninstall", "--json")
	if skillAction(t, out) != "removed" {
		t.Errorf("uninstall: %s", out)
	}
	if _, err := os.Stat(filepath.Dir(p)); !os.IsNotExist(err) {
		t.Errorf("skill dir should be removed when empty")
	}
	out, _, _ = run(t, "skill", "uninstall", "--json")
	if skillAction(t, out) != "absent" {
		t.Errorf("second uninstall: %s", out)
	}
}

func TestSkillNeverClobbersHandWrittenFile(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	p := filepath.Join(dir, skills.Name, "SKILL.md")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("my own version\n"), 0o644)

	if _, _, code := run(t, "skill", "install", "--dir", dir, "--json"); code == 0 {
		t.Error("install should refuse to replace a hand-written SKILL.md")
	}
	if _, _, code := run(t, "skill", "uninstall", "--dir", dir, "--json"); code == 0 {
		t.Error("uninstall should refuse to remove a hand-written SKILL.md")
	}
	if got, _ := os.ReadFile(p); string(got) != "my own version\n" {
		t.Errorf("file changed: %q", got)
	}
	out, _, code := run(t, "skill", "install", "--dir", dir, "--force", "--json")
	if code != 0 || skillAction(t, out) != "updated" {
		t.Errorf("--force: %d %s", code, out)
	}
}

func TestSkillShowMatchesRepoFile(t *testing.T) {
	isolate(t)
	out, _, _ := run(t, "skill", "show")
	if out != skills.SKILL || !strings.Contains(out, "todo agent-help") {
		t.Errorf("show output differs from the embedded skill")
	}
}
