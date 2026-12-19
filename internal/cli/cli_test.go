package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/config"
	"github.com/davidwallace80/microsoft-todo-cli/internal/output"
)

// run executes the CLI in-process and returns stdout, stderr and exit code.
func run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	return runWith(t, nil, args...)
}

var sydney, _ = time.LoadLocation("Australia/Sydney")

// testNow is Saturday 2026-12-19, 10:00 in Sydney.
var testNow = time.Date(2026, 12, 19, 10, 0, 0, 0, sydney)

func runWith(t *testing.T, setup func(*app), args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	jsonMode := false
	for _, a := range args {
		if a == "--json" {
			jsonMode = true
		}
	}
	a := &app{out: &output.Printer{JSON: jsonMode, Out: &out, Err: &errb}, clock: func() time.Time { return testNow }}
	if setup != nil {
		setup(a)
	}
	root := newRootCmd(a)
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&errb)
	code := apperr.ExitOK
	if err := root.ExecuteContext(context.Background()); err != nil {
		if _, ok := err.(*apperr.Error); !ok {
			err = apperr.Wrap(apperr.CodeUsage, err, "invalid usage")
		}
		code = a.out.Error(err)
	}
	return out.String(), errb.String(), code
}

func isolate(t *testing.T) {
	t.Setenv("TODO_CONFIG_DIR", t.TempDir())
	t.Setenv("TODO_CACHE_DIR", t.TempDir())
	t.Setenv("TODO_CLIENT_ID", "")
	t.Setenv("TODO_LIST", "")
	t.Setenv("TODO_OUTPUT", "")
	t.Setenv("TZ", "Australia/Sydney") // due dates are sent with the local zone name
}

func errorCode(t *testing.T, stderr string) string {
	t.Helper()
	var env struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(stderr)), &env); err != nil {
		t.Fatalf("stderr is not a JSON error envelope: %q", stderr)
	}
	return env.Error.Code
}

func TestWhoamiNotLoggedIn(t *testing.T) {
	isolate(t) // no client_id set: the built-in default is used
	stdout, stderr, code := run(t, "whoami", "--json")
	if code != apperr.ExitAuthRequired || errorCode(t, stderr) != apperr.CodeAuthRequired {
		t.Errorf("code=%d stderr=%q", code, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout should be empty, got %q", stdout)
	}
}

func TestUsageErrors(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{
		{"nope", "--json"},
		{"whoami", "--bogus", "--json"},
		{"config", "set", "colour", "red", "--json"},
	} {
		_, stderr, code := run(t, args...)
		if code != apperr.ExitUsage || errorCode(t, stderr) != apperr.CodeUsage {
			t.Errorf("%v: code=%d stderr=%q", args, code, stderr)
		}
	}
}

func TestConfigSetGet(t *testing.T) {
	isolate(t)
	if _, _, code := run(t, "config", "set", "default_list", "Groceries"); code != 0 {
		t.Fatalf("set exit %d", code)
	}
	stdout, _, code := run(t, "config", "get", "--json")
	if code != 0 {
		t.Fatalf("get exit %d", code)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	if got["default_list"] != "Groceries" || got["client_id"] != config.DefaultClientID {
		t.Errorf("got %v", got)
	}
}
