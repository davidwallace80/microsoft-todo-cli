package cli

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

// withStdin replaces os.Stdin for the duration of a test.
func withStdin(t *testing.T, input string) {
	t.Helper()
	r, w, _ := os.Pipe()
	w.WriteString(input)
	w.Close()
	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = old })
}

func TestAddSendsDueWithLocalZone(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "add", "Buy milk", "-l", "groc", "--due", "tomorrow", "--important", "--note", "oat", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var body map[string]any
	json.Unmarshal([]byte(f.bodies[0]), &body)
	want := map[string]any{
		"title":       "Buy milk",
		"importance":  "high",
		"body":        map[string]any{"content": "oat", "contentType": "text"},
		"dueDateTime": map[string]any{"dateTime": "2026-12-20T00:00:00", "timeZone": "Australia/Sydney"},
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("POST body = %v\nwant %v", body, want)
	}
	var res map[string]any
	json.Unmarshal([]byte(out), &res)
	if res["existed"] != false || res["list"] != "Groceries" || res["id"] == "" {
		t.Errorf("result = %v", res)
	}
}

func TestAddIfMissing(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, _, code := runWith(t, withFake(t, f), "add", "  pay RENT ", "--if-missing", "--json")
	if code != 0 || len(f.writes()) != 0 {
		t.Fatalf("exit %d writes %v", code, f.writes())
	}
	var res map[string]any
	json.Unmarshal([]byte(out), &res)
	if res["existed"] != true || res["id"] != "T-today" {
		t.Errorf("result = %v", res)
	}
	// A completed task with the same title doesn't count.
	runWith(t, withFake(t, f), "add", "Old thing", "--if-missing", "--json")
	if len(f.writes()) != 1 {
		t.Errorf("expected a POST for a title only matching a completed task: %v", f.writes())
	}
}

func TestAddStdin(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	withStdin(t, `{"title":"One","due":"fri"}`+"\n\n"+`{"title":"Two","list":"Tasks","important":true}`+"\n")
	out, stderr, code := runWith(t, withFake(t, f), "add", "--stdin", "-l", "groc", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var res []map[string]any
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res) != 2 {
		t.Fatalf("out = %s", out)
	}
	if res[0]["list"] != "Groceries" || res[0]["due"] != "2026-12-25" || res[1]["list"] != "Tasks" || res[1]["important"] != true {
		t.Errorf("results = %v", res)
	}
}

func TestAddStdinValidatesBeforeCreating(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	withStdin(t, `{"title":"Fine"}`+"\n"+`{"title":"Bad","due":"someday"}`+"\n")
	_, stderr, code := runWith(t, withFake(t, f), "add", "--stdin", "--json")
	if code != apperr.ExitUsage || !strings.Contains(stderr, "line 2") || len(f.writes()) != 0 {
		t.Errorf("exit %d writes %v stderr %s", code, f.writes(), stderr)
	}
}

func TestEdit(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "edit", "T-today", "--due", "none", "--important=false", "--title", "Pay rent!", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if !strings.Contains(f.bodies[0], `"dueDateTime":null`) || !strings.Contains(f.bodies[0], `"importance":"normal"`) {
		t.Errorf("PATCH body = %s", f.bodies[0])
	}
	var v map[string]any
	json.Unmarshal([]byte(out), &v)
	if v["due"] != nil || v["important"] != false || v["title"] != "Pay rent!" {
		t.Errorf("result = %v", v)
	}
	if _, _, code := runWith(t, withFake(t, f), "edit", "T-today", "--json"); code != apperr.ExitUsage {
		t.Errorf("no-op edit exit %d", code)
	}
}

func TestDoneUndo(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	runWith(t, withFake(t, f), "ls") // rows: T-today, T-later, T-nodue
	out, stderr, code := runWith(t, withFake(t, f), "done", "1", "T-done", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	// T-done is already completed: reported, but not patched.
	if got := f.writes(); len(got) != 1 || !strings.HasSuffix(got[0], "/T-today") {
		t.Errorf("writes = %v", got)
	}
	var res []map[string]any
	json.Unmarshal([]byte(out), &res)
	if len(res) != 2 || res[0]["completed"] != true || res[0]["completed_date"] != "2026-12-19" || res[1]["id"] != "T-done" {
		t.Errorf("results = %v", res)
	}

	out, _, _ = runWith(t, withFake(t, f), "undo", "T-today", "--json")
	json.Unmarshal([]byte(out), &res)
	if res[0]["status"] != "notStarted" || res[0]["completed_date"] != nil {
		t.Errorf("undo = %v", res)
	}
}

func TestBatchResolvesAllRefsFirst(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	_, _, code := runWith(t, withFake(t, f), "done", "T-today", "T-missing", "--json")
	if code != apperr.ExitNotFound || len(f.writes()) != 0 {
		t.Errorf("exit %d writes %v", code, f.writes())
	}
}

func TestRm(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, _, code := runWith(t, withFake(t, f), "rm", "T-milk", "T-nodue", "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var res []map[string]any
	json.Unmarshal([]byte(out), &res)
	if len(res) != 2 || res[0]["deleted"] != true || res[0]["title"] != "Milk" || res[0]["list"] != "Groceries" {
		t.Errorf("results = %v", res)
	}
	if len(f.tasks["L-groc"]) != 0 {
		t.Errorf("milk not deleted")
	}
	// Gone now, and forgotten from the cache.
	if _, _, code := runWith(t, withFake(t, f), "show", "T-milk", "--json"); code != apperr.ExitNotFound {
		t.Errorf("show after rm exit %d", code)
	}
}
