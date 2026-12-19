package cli

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

func decodeObj(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not a JSON object: %v\n%s", err, s)
	}
	return m
}

func TestAddReminderAndRepeat(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, stderr, code := runWith(t, withFake(t, f), "add", "Bins out", "--due", "tue", "--repeat", "weekly", "--remind", "mon 7pm", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	b := f.body(t, 0)
	if !reflect.DeepEqual(b["dueDateTime"], map[string]any{"dateTime": "2026-12-22T00:00:00", "timeZone": "Australia/Sydney"}) {
		t.Errorf("due = %v", b["dueDateTime"])
	}
	// Reminders keep their exact time, sent as UTC: 7pm Mon 21 Dec AEDT = 08:00 UTC.
	if !reflect.DeepEqual(b["reminderDateTime"], map[string]any{"dateTime": "2026-12-21T08:00:00", "timeZone": "UTC"}) || b["isReminderOn"] != true {
		t.Errorf("reminder = %v on=%v", b["reminderDateTime"], b["isReminderOn"])
	}
	rec := b["recurrence"].(map[string]any)
	if p := rec["pattern"].(map[string]any); p["type"] != "weekly" || !reflect.DeepEqual(p["daysOfWeek"], []any{"tuesday"}) {
		t.Errorf("pattern = %v", p)
	}
	if r := rec["range"].(map[string]any); r["startDate"] != "2026-12-22" || r["type"] != "noEnd" {
		t.Errorf("range = %v", r)
	}
	v := decodeObj(t, out)
	if v["repeat"] != "weekly on Tue" || v["recurring"] != true || v["reminder"] != "2026-12-21T19:00:00+11:00" {
		t.Errorf("view = %v", v)
	}
}

func TestAddRepeatWithoutDueStartsOnMatchingDay(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	// testNow is a Saturday: weekdays should start Monday.
	if _, stderr, code := runWith(t, withFake(t, f), "add", "Standup", "--repeat", "weekdays", "--json"); code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	due := f.body(t, 0)["dueDateTime"].(map[string]any)
	if due["dateTime"] != "2026-12-21T00:00:00" {
		t.Errorf("due = %v", due)
	}
}

func TestAddWithSteps(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	out, _, code := runWith(t, withFake(t, f), "add", "Pack", "--step", "passport", "--step", " ", "--step", "charger", "--json")
	if code != 0 {
		t.Fatal(code)
	}
	var v struct {
		Steps []map[string]any `json:"steps"`
	}
	json.Unmarshal([]byte(out), &v)
	if len(v.Steps) != 2 || v.Steps[1]["title"] != "charger" {
		t.Errorf("steps = %v", v.Steps)
	}
}

func TestAddTimingErrorsBeforeWriting(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{
		{"add", "x", "--repeat", "sometimes"},
		{"add", "x", "--remind", "soonish"},
	} {
		f := newFakeGraph()
		_, stderr, code := runWith(t, withFake(t, f), append(args, "--json")...)
		if code != apperr.ExitUsage || len(f.writes()) != 0 {
			t.Errorf("%v: exit %d writes %v %s", args, code, f.writes(), stderr)
		}
	}
}

func TestEditRepeatKeepsDueAndClearing(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	fake := withFake(t, f)
	// T-later is due 2026-12-21 (a Monday).
	out, stderr, code := runWith(t, fake, "edit", "T-later", "--repeat", "every 2 weeks", "--json")
	if code != 0 {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if v := decodeObj(t, out); v["repeat"] != "fortnightly on Mon" || v["due"] != "2026-12-21" {
		t.Errorf("view = %v", v)
	}
	// Clearing the due date also clears the recurrence.
	out, _, _ = runWith(t, fake, "edit", "T-later", "--due", "none", "--json")
	b := f.body(t, 1)
	if _, ok := b["recurrence"]; !ok || b["recurrence"] != nil || b["dueDateTime"] != nil {
		t.Errorf("PATCH = %v", b)
	}
	if v := decodeObj(t, out); v["repeat"] != nil || v["due"] != nil {
		t.Errorf("view = %v", v)
	}
	// --remind none switches the reminder off.
	runWith(t, fake, "edit", "T-later", "--remind", "none", "--json")
	if b := f.body(t, 2); b["isReminderOn"] != false {
		t.Errorf("PATCH = %v", b)
	}
	if _, _, code := runWith(t, fake, "edit", "T-later", "--due", "none", "--repeat", "daily", "--json"); code != apperr.ExitUsage {
		t.Errorf("--due none with --repeat: exit %d", code)
	}
}

func TestSteps(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	fake := withFake(t, f)
	steps := func(out string) []string {
		var v struct {
			Steps []struct {
				Title   string `json:"title"`
				Checked bool   `json:"checked"`
			} `json:"steps"`
		}
		json.Unmarshal([]byte(out), &v)
		var s []string
		for _, st := range v.Steps {
			mark := " "
			if st.Checked {
				mark = "x"
			}
			s = append(s, mark+st.Title)
		}
		return s
	}
	// T-today starts with [x] Log in, [ ] Transfer.
	out, _, _ := runWith(t, fake, "step", "add", "T-today", "Check balance", "--json")
	if got := steps(out); !reflect.DeepEqual(got, []string{"xLog in", " Transfer", " Check balance"}) {
		t.Errorf("add: %v", got)
	}
	out, _, _ = runWith(t, fake, "step", "check", "T-today", "2", "3", "--json")
	if got := steps(out); !reflect.DeepEqual(got, []string{"xLog in", "xTransfer", "xCheck balance"}) {
		t.Errorf("check: %v", got)
	}
	out, _, _ = runWith(t, fake, "step", "uncheck", "T-today", "S1", "--json")
	if got := steps(out); got[0] != " Log in" {
		t.Errorf("uncheck by id: %v", got)
	}
	out, _, _ = runWith(t, fake, "step", "rename", "T-today", "1", "Sign in", "--json")
	if got := steps(out); got[0] != " Sign in" {
		t.Errorf("rename: %v", got)
	}
	before := len(f.writes())
	_, _, code := runWith(t, fake, "step", "rm", "T-today", "1", "9", "--json")
	if code != apperr.ExitNotFound || len(f.writes()) != before {
		t.Errorf("rm with a bad ref changed things: exit %d", code)
	}
	out, _, _ = runWith(t, fake, "step", "rm", "T-today", "1", "3", "--json")
	if got := steps(out); !reflect.DeepEqual(got, []string{"xTransfer"}) {
		t.Errorf("rm: %v", got)
	}
}

func TestListsAddRenameRm(t *testing.T) {
	isolate(t)
	f := newFakeGraph()
	fake := withFake(t, f)
	out, _, code := runWith(t, fake, "lists", "add", "Holiday", "--json")
	if v := decodeObj(t, out); code != 0 || v["name"] != "Holiday" || v["kind"] != "custom" {
		t.Errorf("add: %d %v", code, v)
	}
	if _, _, code := runWith(t, fake, "lists", "add", "holiday", "--json"); code != apperr.ExitError {
		t.Errorf("duplicate add: exit %d", code)
	}
	out, _, code = runWith(t, fake, "lists", "add", "HOLIDAY", "--if-missing", "--json")
	if v := decodeObj(t, out); code != 0 || v["name"] != "Holiday" || len(f.lists) != 4 {
		t.Errorf("--if-missing: %d %v", code, v)
	}
	out, _, _ = runWith(t, fake, "lists", "rename", "hol", "Holiday 2027", "--json")
	if v := decodeObj(t, out); v["name"] != "Holiday 2027" {
		t.Errorf("rename: %v", v)
	}
	for _, args := range [][]string{{"lists", "rename", "Tasks", "x"}, {"lists", "rm", "Tasks", "--yes"}} {
		if _, stderr, code := runWith(t, fake, append(args, "--json")...); code != apperr.ExitUsage || !strings.Contains(stderr, "built-in") {
			t.Errorf("%v: exit %d %s", args, code, stderr)
		}
	}
	// rm needs --yes and says how many tasks would go.
	before := len(f.writes())
	_, stderr, code := runWith(t, fake, "lists", "rm", "groc", "--json")
	if code != apperr.ExitUsage || !strings.Contains(stderr, "1 task") || len(f.writes()) != before {
		t.Errorf("rm without --yes: exit %d %s", code, stderr)
	}
	out, _, code = runWith(t, fake, "lists", "rm", "groc", "--yes", "--json")
	if v := decodeObj(t, out); code != 0 || v["deleted"] != true || v["tasks"] != float64(1) || v["name"] != "Groceries" {
		t.Errorf("rm: %d %v", code, v)
	}
}
