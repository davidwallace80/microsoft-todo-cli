package cli

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

func decodeTasks(t *testing.T, s string) []map[string]any {
	t.Helper()
	var out []map[string]any
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("not a JSON array: %v\n%s", err, s)
	}
	return out
}

func ids(ts []map[string]any) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t["id"].(string))
	}
	return out
}

func TestLsDefaultListOpenSorted(t *testing.T) {
	isolate(t)
	out, stderr, code := runWith(t, withFake(t, newFakeGraph()), "ls", "--json")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	ts := decodeTasks(t, out)
	// Due soonest first, undated last; completed excluded.
	if got, want := ids(ts), []string{"T-today", "T-later", "T-nodue"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	first := ts[0]
	if first["due"] != "2026-12-19" { // 13:00 UTC on the 18th is midnight on the 19th in Sydney
		t.Errorf("due = %v", first["due"])
	}
	if first["note"] != "bank transfer" || first["important"] != true || first["list"] != "Tasks" || first["list_id"] != "L-tasks" {
		t.Errorf("task = %v", first)
	}
	if ts[2]["due"] != nil {
		t.Errorf("undated due should be null, got %v", ts[2]["due"])
	}
}

// The JSON task shape is part of the agent contract.
func TestTaskJSONKeys(t *testing.T) {
	isolate(t)
	out, _, _ := runWith(t, withFake(t, newFakeGraph()), "ls", "--json")
	var keys []string
	for k := range decodeTasks(t, out)[0] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"categories", "completed", "completed_date", "created", "due", "id", "important",
		"list", "list_id", "modified", "note", "recurring", "reminder", "repeat", "status", "title"}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v\nwant   %v", keys, want)
	}
}

func TestLsFilters(t *testing.T) {
	isolate(t)
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"ls", "--done"}, []string{"T-done"}},
		{[]string{"ls", "--all"}, []string{"T-today", "T-later", "T-nodue", "T-done"}},
		{[]string{"ls", "--important"}, []string{"T-today"}},
		{[]string{"ls", "--due-by", "today"}, []string{"T-today"}},
		{[]string{"ls", "--search", "BANK"}, []string{"T-today"}}, // matches the note
		{[]string{"ls", "groc"}, []string{"T-milk"}},
		{[]string{"ls", "-A", "--due-by", "today"}, []string{"T-milk", "T-today"}},
		{[]string{"ls", "-A", "--limit", "1"}, []string{"T-milk"}},
	}
	for _, tt := range tests {
		out, stderr, code := runWith(t, withFake(t, newFakeGraph()), append(tt.args, "--json")...)
		if code != 0 {
			t.Errorf("%v: exit %d %s", tt.args, code, stderr)
			continue
		}
		if got := ids(decodeTasks(t, out)); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%v = %v, want %v", tt.args, got, tt.want)
		}
	}
}

func TestLsEmptyIsArray(t *testing.T) {
	isolate(t)
	out, _, code := runWith(t, withFake(t, newFakeGraph()), "ls", "gift", "--json")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Errorf("exit %d, out %q", code, out)
	}
}

func TestLsUsageAndLookupErrors(t *testing.T) {
	isolate(t)
	tests := []struct {
		args []string
		code string
	}{
		{[]string{"ls", "--all", "--done"}, apperr.CodeUsage},
		{[]string{"ls", "--due-by", "someday"}, apperr.CodeUsage},
		{[]string{"ls", "g"}, apperr.CodeAmbiguous}, // Groceries, Gift ideas
		{[]string{"ls", "nope"}, apperr.CodeNotFound},
	}
	for _, tt := range tests {
		_, stderr, _ := runWith(t, withFake(t, newFakeGraph()), append(tt.args, "--json")...)
		if got := errorCode(t, stderr); got != tt.code {
			t.Errorf("%v: code %q, want %q", tt.args, got, tt.code)
		}
	}
}

func TestRowNumbersFromHumanLs(t *testing.T) {
	isolate(t)
	fake := withFake(t, newFakeGraph())
	out, _, _ := runWith(t, fake, "ls")
	if !strings.Contains(out, "Pay rent !") || !strings.Contains(out, "today") {
		t.Errorf("table:\n%s", out)
	}
	// An agent's JSON listing must not renumber the human's rows.
	runWith(t, fake, "ls", "groc", "--json")

	out, stderr, code := runWith(t, fake, "show", "2", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	var v map[string]any
	json.Unmarshal([]byte(out), &v)
	if v["id"] != "T-later" {
		t.Errorf("row 2 = %v, want T-later", v["id"])
	}
}

func TestShowWithSteps(t *testing.T) {
	isolate(t)
	out, _, code := runWith(t, withFake(t, newFakeGraph()), "show", "T-today", "--json")
	if code != 0 {
		t.Fatal(code)
	}
	var v struct {
		Steps []map[string]any `json:"steps"`
	}
	json.Unmarshal([]byte(out), &v)
	if len(v.Steps) != 2 || v.Steps[0]["checked"] != true || v.Steps[1]["title"] != "Transfer" {
		t.Errorf("steps = %v", v.Steps)
	}
	out, _, _ = runWith(t, withFake(t, newFakeGraph()), "show", "T-nodue", "--json")
	if !strings.Contains(out, `"steps": []`) {
		t.Errorf("no steps should be [], got %s", out)
	}
}

func TestShowFindsIDInOtherList(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "show", "T-milk", "--json")
	if code != 0 || !strings.Contains(out, `"list": "Groceries"`) {
		t.Fatalf("exit %d %s %s", code, out, stderr)
	}
	// Second time it should go straight to the remembered list.
	f.calls = nil
	runWith(t, withFake(t, f), "show", "T-milk", "--json")
	for _, c := range f.calls {
		if strings.Contains(c, "L-tasks/tasks/T-milk") {
			t.Errorf("searched the default list again: %v", f.calls)
		}
	}
}

func TestShowMissing(t *testing.T) {
	isolate(t)
	_, stderr, code := runWith(t, withFake(t, newFakeGraph()), "show", "T-nope", "--json")
	if code != apperr.ExitNotFound || !strings.Contains(stderr, "any list") {
		t.Errorf("exit %d %s", code, stderr)
	}
	_, stderr, code = runWith(t, withFake(t, newFakeGraph()), "show", "1", "--json")
	if code != apperr.ExitNotFound || !strings.Contains(stderr, "todo ls") {
		t.Errorf("no rows: exit %d %s", code, stderr)
	}
}

func TestListsMarksDefault(t *testing.T) {
	isolate(t)
	out, _, _ := runWith(t, withFake(t, newFakeGraph()), "lists", "--json")
	var ls []map[string]any
	json.Unmarshal([]byte(out), &ls)
	if len(ls) != 3 || ls[0]["is_default"] != true || ls[0]["kind"] != "default" || ls[1]["is_default"] != false || ls[2]["is_shared"] != true {
		t.Errorf("lists = %v", ls)
	}
	t.Setenv("TODO_LIST", "groceries")
	out, _, _ = runWith(t, withFake(t, newFakeGraph()), "lists", "--json")
	json.Unmarshal([]byte(out), &ls)
	if ls[0]["is_default"] != false || ls[1]["is_default"] != true {
		t.Errorf("configured default not marked: %v", ls)
	}
}
