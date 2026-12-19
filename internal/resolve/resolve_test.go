package resolve

import (
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/state"
)

var lists = []graph.TaskList{
	{ID: "L1", DisplayName: "Tasks", WellknownListName: "defaultList"},
	{ID: "L2", DisplayName: "Personal"},
	{ID: "L3", DisplayName: "Groceries"},
	{ID: "L4", DisplayName: "Grocery ideas"},
	{ID: "L5", DisplayName: "Work"},
	{ID: "L6", DisplayName: "work"},
}

func TestList(t *testing.T) {
	tests := []struct {
		ref, def, want, code string
	}{
		{"", "", "L1", ""},
		{"", "personal", "L2", ""},
		{"", "nope", "", apperr.CodeNotFound},
		{"L3", "", "L3", ""},
		{"groceries", "", "L3", ""},
		{"PERS", "", "L2", ""},
		{"groc", "", "", apperr.CodeAmbiguous},
		{"work", "", "", apperr.CodeAmbiguous}, // two exact case-insensitive matches
		{"zzz", "", "", apperr.CodeNotFound},
	}
	for _, tt := range tests {
		l, err := List(lists, tt.ref, tt.def)
		if tt.code != "" {
			if apperr.From(err).Code != tt.code {
				t.Errorf("%q/%q: err = %v, want %s", tt.ref, tt.def, err, tt.code)
			}
			continue
		}
		if err != nil || l.ID != tt.want {
			t.Errorf("%q/%q: got %v %v, want %s", tt.ref, tt.def, l, err, tt.want)
		}
	}
}

func TestListExactBeatsPrefix(t *testing.T) {
	ls := []graph.TaskList{{ID: "A", DisplayName: "Home"}, {ID: "B", DisplayName: "Home reno"}}
	l, err := List(ls, "home", "")
	if err != nil || l.ID != "A" {
		t.Errorf("got %v %v", l, err)
	}
}

func TestTask(t *testing.T) {
	st := &state.State{
		Rows:  []state.Row{{ID: "T1", ListID: "L1"}, {ID: "T2", ListID: "L2"}},
		Known: map[string]string{"T9": "L5"},
	}
	r, err := Task("2", st)
	if err != nil || r != (TaskRef{"T2", "L2"}) {
		t.Errorf("row: %v %v", r, err)
	}
	r, _ = Task("T9", st)
	if r != (TaskRef{"T9", "L5"}) {
		t.Errorf("known id: %v", r)
	}
	r, _ = Task("T42", st)
	if r != (TaskRef{"T42", ""}) {
		t.Errorf("unknown id: %v", r)
	}
	if _, err := Task("3", st); apperr.From(err).Code != apperr.CodeNotFound {
		t.Errorf("out of range: %v", err)
	}
	if _, err := Task("1", &state.State{}); apperr.From(err).Code != apperr.CodeNotFound {
		t.Errorf("no rows: %v", err)
	}
}
