package cli

import (
	"strings"
	"testing"
)

func TestAgentHelpCoversEveryCommand(t *testing.T) {
	isolate(t)
	out, _, code := run(t, "agent-help")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	root := newRootCmd(&app{})
	for _, c := range root.Commands() {
		if c.Hidden || c.Name() == "help" || c.Name() == "completion" || c.Name() == "agent-help" || c.Name() == "skill" {
			continue
		}
		if !strings.Contains(out, "todo "+c.Name()) {
			t.Errorf("agent-help doesn't mention %q", c.Name())
		}
	}
	for _, s := range []string{"--if-missing", "--due-by", "auth_required", `"existed"`, "--stdin",
		"--remind", "--repeat", "todo step check", "todo lists rm", `"repeat"`} {
		if !strings.Contains(out, s) {
			t.Errorf("agent-help doesn't mention %s", s)
		}
	}
}
