package cli

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
)

func decodeArr(t *testing.T, s string) []map[string]any {
	t.Helper()
	var v []map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("not a JSON array: %v\n%s", err, s)
	}
	return v
}

func TestAddTags(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "add", "Call plumber", "--tag", "Home", "--tag", " home ", "--tag", "Urgent", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if got := f.body(t, 0)["categories"]; !reflect.DeepEqual(got, []any{"Home", "Urgent"}) {
		t.Errorf("categories sent = %v", got)
	}
	if v := decodeObj(t, out); !reflect.DeepEqual(v["categories"], []any{"Home", "Urgent"}) {
		t.Errorf("view = %v", v["categories"])
	}
	// No --tag: categories aren't sent at all.
	runWith(t, withFake(t, f), "add", "Plain", "--json")
	if _, ok := f.body(t, 1)["categories"]; ok {
		t.Errorf("categories sent without --tag: %v", f.body(t, 1))
	}
}

func TestEditTags(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	f.tasks["L-groc"][0].Categories = []string{"Dairy", "Weekly"}
	steps := []struct {
		args []string
		want []any
	}{
		{[]string{"--tag", "Fresh", "--tag", "dairy"}, []any{"Dairy", "Weekly", "Fresh"}},
		{[]string{"--untag", "WEEKLY"}, []any{"Dairy", "Fresh"}},
		{[]string{"--clear-tags", "--tag", "Only"}, []any{"Only"}},
		{[]string{"--clear-tags"}, []any{}},
	}
	for i, s := range steps {
		args := append([]string{"edit", "T-milk", "--json"}, s.args...)
		if _, stderr, code := runWith(t, withFake(t, f), args...); code != 0 {
			t.Fatalf("%v: exit %d %s", s.args, code, stderr)
		}
		if got := f.body(t, i)["categories"]; !reflect.DeepEqual(got, s.want) {
			t.Errorf("%v: categories = %v, want %v", s.args, got, s.want)
		}
	}
	_, stderr, code := runWith(t, withFake(t, f), "edit", "T-milk", "--clear-tags", "--untag", "x", "--json")
	if code != apperr.ExitUsage || errorCode(t, stderr) != apperr.CodeUsage {
		t.Errorf("--clear-tags with --untag: exit %d %s", code, stderr)
	}
}

func TestLsTagFilter(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	f.tasks["L-tasks"][1].Categories = []string{"Work"}
	f.tasks["L-groc"][0].Categories = []string{"work", "Dairy"}
	out, stderr, code := runWith(t, withFake(t, f), "ls", "-A", "--tag", "WORK", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var titles []string
	for _, v := range decodeArr(t, out) {
		titles = append(titles, v["title"].(string))
	}
	slices.Sort(titles)
	if !reflect.DeepEqual(titles, []string{"Later", "Milk"}) {
		t.Errorf("titles = %v", titles)
	}
	// The human table shows a tags column.
	out, _, _ = runWith(t, withFake(t, f), "ls", "-A")
	if !strings.Contains(out, "#work #Dairy") {
		t.Errorf("table has no tags:\n%s", out)
	}
}

func TestNoteAppends(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "note", "T-today", "ref 123", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	want := map[string]any{"content": "  bank transfer\nref 123", "contentType": "text"}
	if got := f.body(t, 0)["body"]; !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v", got)
	}
	if v := decodeObj(t, out); v["note"] != "bank transfer\nref 123" {
		t.Errorf("note = %q", v["note"])
	}
	// A task without a note just gets the text.
	runWith(t, withFake(t, f), "note", "T-milk", "first", "--json")
	if got := f.body(t, 1)["body"]; !reflect.DeepEqual(got, map[string]any{"content": "first", "contentType": "text"}) {
		t.Errorf("body = %v", got)
	}
	if _, stderr, code := runWith(t, withFake(t, f), "note", "T-milk", "  ", "--json"); code != apperr.ExitUsage {
		t.Errorf("empty note: exit %d %s", code, stderr)
	}
}

func TestAppendNoteHTML(t *testing.T) {
	got := appendNote(&graph.ItemBody{Content: "<p>hi</p>", ContentType: "html"}, "a<b\nc")
	if got.Content != "<p>hi</p><br>a&lt;b<br>c" || got.ContentType != "html" {
		t.Errorf("got %+v", got)
	}
}

func TestClearNeedsYes(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	_, stderr, code := runWith(t, withFake(t, f), "clear", "--json")
	if code != apperr.ExitUsage || !strings.Contains(stderr, "1 completed task") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if w := f.writes(); len(w) != 0 {
		t.Fatalf("wrote without --yes: %v", w)
	}
	out, stderr, code := runWith(t, withFake(t, f), "clear", "--yes", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if w := f.writes(); !reflect.DeepEqual(w, []string{"DELETE /me/todo/lists/L-tasks/tasks/T-done"}) {
		t.Errorf("writes = %v", w)
	}
	if v := decodeArr(t, out); len(v) != 1 || v[0]["title"] != "Old thing" {
		t.Errorf("result = %v", v)
	}
	// Nothing to clear: fine without --yes.
	out, stderr, code = runWith(t, withFake(t, f), "clear", "groceries", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("empty clear: exit %d out=%q err=%s", code, out, stderr)
	}
}

func TestMoveCopiesEverything(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	f.links["T-today"] = []graph.LinkedResource{{ID: "R1", WebURL: "https://example.com/bill", ApplicationName: "Bank", DisplayName: "Bill"}}
	pay := &f.tasks["L-tasks"][2]
	pay.Categories = []string{"Money"}
	pay.IsReminderOn = true
	pay.ReminderDateTime = &graph.DateTimeTimeZone{DateTime: "2026-12-18T22:00:00.0000000", TimeZone: "UTC"}

	// Row numbers from a human ls follow the task to its new ID.
	if _, stderr, code := runWith(t, withFake(t, f), "ls"); code != 0 {
		t.Fatalf("ls: exit %d %s", code, stderr)
	}
	f.calls = nil
	out, stderr, code := runWith(t, withFake(t, f), "mv", "1", "--to", "groc", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	wantWrites := []string{
		"POST /me/todo/lists/L-groc/tasks",
		"POST /me/todo/lists/L-groc/tasks/T-new1/checklistItems",
		"POST /me/todo/lists/L-groc/tasks/T-new1/checklistItems",
		"POST /me/todo/lists/L-groc/tasks/T-new1/linkedResources",
		"DELETE /me/todo/lists/L-tasks/tasks/T-today",
	}
	if w := f.writes(); !reflect.DeepEqual(w, wantWrites) {
		t.Fatalf("writes = %v", w)
	}
	b := f.body(t, 0)
	// Due back as local midnight with the zone, not Graph's stored UTC value.
	if !reflect.DeepEqual(b["dueDateTime"], map[string]any{"dateTime": "2026-12-19T00:00:00", "timeZone": "Australia/Sydney"}) {
		t.Errorf("due = %v", b["dueDateTime"])
	}
	if b["title"] != "Pay rent" || b["importance"] != "high" || b["isReminderOn"] != true ||
		!reflect.DeepEqual(b["categories"], []any{"Money"}) ||
		!reflect.DeepEqual(b["body"], map[string]any{"content": "  bank transfer \n", "contentType": "text"}) {
		t.Errorf("create body = %v", b)
	}
	if got := f.steps["T-new1"]; len(got) != 2 || !got[0].IsChecked || got[1].IsChecked || got[0].DisplayName != "Log in" {
		t.Errorf("steps = %+v", got)
	}
	if got := f.links["T-new1"]; len(got) != 1 || got[0].WebURL != "https://example.com/bill" {
		t.Errorf("links = %+v", got)
	}
	v := decodeArr(t, out)
	if len(v) != 1 || v[0]["id"] != "T-new1" || v[0]["from_id"] != "T-today" || v[0]["list"] != "Groceries" ||
		v[0]["from_list"] != "Tasks" || v[0]["moved"] != true {
		t.Errorf("result = %v", v)
	}
	out, stderr, code = runWith(t, withFake(t, f), "show", "1", "--json")
	if code != 0 || decodeObj(t, out)["id"] != "T-new1" {
		t.Errorf("row 1 after move: exit %d %s %s", code, out, stderr)
	}
}

func TestMoveSameListIsNoop(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "mv", "T-milk", "--to", "Groceries", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if w := f.writes(); len(w) != 0 {
		t.Errorf("writes = %v", w)
	}
	if v := decodeArr(t, out); v[0]["moved"] != false || v[0]["id"] != "T-milk" {
		t.Errorf("result = %v", v)
	}
}

func TestMoveRollsBackOnFailure(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	f.fail = func(method, path string) bool { return method == "POST" && strings.HasSuffix(path, "/checklistItems") }
	_, stderr, code := runWith(t, withFake(t, f), "mv", "T-today", "--to", "Groceries", "--json")
	if code == 0 || !strings.Contains(stderr, "nothing was moved") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	want := []string{
		"POST /me/todo/lists/L-groc/tasks",
		"POST /me/todo/lists/L-groc/tasks/T-new1/checklistItems",
		"DELETE /me/todo/lists/L-groc/tasks/T-new1",
	}
	if w := f.writes(); !reflect.DeepEqual(w, want) {
		t.Errorf("writes = %v", w)
	}
	if len(f.tasks["L-groc"]) != 1 || len(f.tasks["L-tasks"]) != 4 {
		t.Errorf("lists changed: groc=%d tasks=%d", len(f.tasks["L-groc"]), len(f.tasks["L-tasks"]))
	}
}

func TestMoveRefusals(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	f.tasks["L-groc"][0].HasAttachments = true
	for _, args := range [][]string{
		{"mv", "T-milk", "--json"},                                  // no --to
		{"mv", "T-milk", "--to", "Tasks", "--json"},                 // attachments
		{"mv", "T-nodue", "T-milk", "--to", "Gift ideas", "--json"}, // attachments, nothing moved first
	} {
		_, stderr, code := runWith(t, withFake(t, f), args...)
		if code != apperr.ExitUsage {
			t.Errorf("%v: exit %d %s", args, code, stderr)
		}
	}
	if w := f.writes(); len(w) != 0 {
		t.Errorf("writes = %v", w)
	}
	if _, stderr, code := runWith(t, withFake(t, f), "mv", "T-milk", "--to", "Tasks", "--force", "--json"); code != 0 {
		t.Errorf("--force: exit %d %s", code, stderr)
	}
}

func TestCompletion(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	runWith(t, withFake(t, f), "ls")
	out, _, _ := runWith(t, withFake(t, f), "__complete", "done", "1", "")
	if strings.Contains(out, "1\tPay rent") || !strings.Contains(out, "2\tLater") {
		t.Errorf("task refs:\n%s", out)
	}
	out, _, _ = runWith(t, withFake(t, f), "__complete", "add", "x", "--list", "g")
	if !strings.Contains(out, "Groceries\n") || !strings.Contains(out, "Gift ideas\n") || strings.Contains(out, "Tasks\n") {
		t.Errorf("lists:\n%s", out)
	}
	out, _, _ = runWith(t, withFake(t, f), "__complete", "mv", "1", "--to", "")
	if !strings.Contains(out, "Tasks\n") {
		t.Errorf("--to:\n%s", out)
	}
}
