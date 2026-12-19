package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
)

// fakeGraph is an in-memory stand-in for the Graph To Do endpoints.
type fakeGraph struct {
	mu     sync.Mutex
	lists  []graph.TaskList
	tasks  map[string][]graph.Task // list ID → tasks
	steps  map[string][]graph.ChecklistItem
	links  map[string][]graph.LinkedResource
	fail   func(method, path string) bool // optional: make matching requests fail with 500
	calls  []string
	bodies []string // request bodies of writes, in order
	nextID int
}

type fakeToken struct{}

func (fakeToken) Token(context.Context) (string, error) { return "tok", nil }

func newFakeGraph() *fakeGraph {
	due := func(dt string) *graph.DateTimeTimeZone { return &graph.DateTimeTimeZone{DateTime: dt, TimeZone: "UTC"} }
	return &fakeGraph{
		lists: []graph.TaskList{
			{ID: "L-tasks", DisplayName: "Tasks", WellknownListName: "defaultList", IsOwner: true},
			{ID: "L-groc", DisplayName: "Groceries", WellknownListName: "none", IsOwner: true},
			{ID: "L-gift", DisplayName: "Gift ideas", WellknownListName: "none", IsOwner: true, IsShared: true},
		},
		tasks: map[string][]graph.Task{
			"L-tasks": {
				{ID: "T-nodue", Title: "No due date", Status: "notStarted", Importance: "normal", CreatedDateTime: "2026-12-01T00:00:00Z"},
				// Due 2026-12-21 in Sydney = 2026-12-20T13:00 UTC.
				{ID: "T-later", Title: "Later", Status: "notStarted", Importance: "normal", DueDateTime: due("2026-12-20T13:00:00.0000000"), CreatedDateTime: "2026-12-02T00:00:00Z"},
				{ID: "T-today", Title: "Pay rent", Status: "notStarted", Importance: "high", DueDateTime: due("2026-12-18T13:00:00.0000000"), CreatedDateTime: "2026-12-03T00:00:00Z",
					Body: &graph.ItemBody{Content: "  bank transfer \n", ContentType: "text"}},
				{ID: "T-done", Title: "Old thing", Status: "completed", Importance: "normal", CompletedDateTime: due("2026-12-10T00:00:00.0000000"), CreatedDateTime: "2026-11-01T00:00:00Z"},
			},
			"L-groc": {
				{ID: "T-milk", Title: "Milk", Status: "notStarted", Importance: "normal", DueDateTime: due("2026-12-17T13:00:00.0000000"), CreatedDateTime: "2026-12-04T00:00:00Z"},
			},
		},
		steps: map[string][]graph.ChecklistItem{
			"T-today": {{ID: "S1", DisplayName: "Log in", IsChecked: true}, {ID: "S2", DisplayName: "Transfer"}},
		},
		links: map[string][]graph.LinkedResource{},
	}
}

func (f *fakeGraph) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	if f.fail != nil && f.fail(r.Method, r.URL.Path) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"code":"generalException","message":"boom"}}`))
		return
	}
	if r.Method != http.MethodGet {
		b, _ := io.ReadAll(r.Body)
		f.bodies = append(f.bodies, string(b))
		f.write(w, r.Method, strings.Split(strings.Trim(r.URL.Path, "/"), "/"), b)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // me todo lists {id} tasks {id} checklistItems
	write := func(v any) { json.NewEncoder(w).Encode(v) }
	notFound := func() {
		w.WriteHeader(http.StatusBadRequest) // what Graph really does for a task in the wrong list
		w.Write([]byte(`{"error":{"code":"invalidRequest","message":"Parent folder specified does not contain a Task with given Id"}}`))
	}
	switch {
	case len(parts) == 3:
		write(map[string]any{"value": f.lists})
	case len(parts) == 5:
		filter := r.URL.Query().Get("$filter")
		var out []graph.Task
		for _, t := range f.tasks[parts[3]] {
			if strings.Contains(filter, "status ne 'completed'") && t.Status == "completed" ||
				strings.Contains(filter, "status eq 'completed'") && t.Status != "completed" ||
				strings.Contains(filter, "importance eq 'high'") && t.Importance != "high" {
				continue
			}
			out = append(out, t)
		}
		if out == nil {
			out = []graph.Task{}
		}
		write(map[string]any{"value": out})
	case len(parts) == 6:
		for _, t := range f.tasks[parts[3]] {
			if t.ID == parts[5] {
				write(t)
				return
			}
		}
		notFound()
	case len(parts) == 7 && parts[6] == "checklistItems":
		items := f.steps[parts[5]]
		if items == nil {
			items = []graph.ChecklistItem{}
		}
		write(map[string]any{"value": items})
	case len(parts) == 7 && parts[6] == "linkedResources":
		links := f.links[parts[5]]
		if links == nil {
			links = []graph.LinkedResource{}
		}
		write(map[string]any{"value": links})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// withFake points the app at a fake Graph server.
func withFake(t *testing.T, f *fakeGraph) func(*app) {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return func(a *app) {
		a.newGraph = func() (*graph.Client, error) {
			c := graph.New(fakeToken{})
			c.BaseURL = srv.URL
			return c, nil
		}
	}
}

// write handles POST/PATCH/DELETE on tasks.
func (f *fakeGraph) write(w http.ResponseWriter, method string, parts []string, body []byte) {
	if len(parts) <= 4 {
		f.writeList(w, method, parts, body)
		return
	}
	if len(parts) >= 7 && parts[6] == "checklistItems" {
		f.writeStep(w, method, parts, body)
		return
	}
	if len(parts) == 7 && parts[6] == "linkedResources" && method == http.MethodPost {
		var r graph.LinkedResource
		json.Unmarshal(body, &r)
		f.nextID++
		r.ID = fmt.Sprintf("R-new%d", f.nextID)
		f.links[parts[5]] = append(f.links[parts[5]], r)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(r)
		return
	}
	listID := parts[3]
	find := func(id string) int {
		for i, t := range f.tasks[listID] {
			if t.ID == id {
				return i
			}
		}
		return -1
	}
	var patch struct {
		Title       *string                 `json:"title"`
		Status      *string                 `json:"status"`
		Importance  *string                 `json:"importance"`
		Body        *graph.ItemBody         `json:"body"`
		DueDateTime *graph.DateTimeTimeZone `json:"dueDateTime"`
		Reminder    *graph.DateTimeTimeZone `json:"reminderDateTime"`
		ReminderOn  *bool                   `json:"isReminderOn"`
		Recurrence  *graph.Recurrence       `json:"recurrence"`
		Categories  []string                `json:"categories"`
	}
	json.Unmarshal(body, &patch)
	var raw map[string]json.RawMessage
	json.Unmarshal(body, &raw)
	apply := func(t *graph.Task) {
		if patch.Title != nil {
			t.Title = *patch.Title
		}
		if patch.Importance != nil {
			t.Importance = *patch.Importance
		}
		if patch.Body != nil {
			t.Body = patch.Body
		}
		if _, ok := raw["dueDateTime"]; ok {
			t.DueDateTime = patch.DueDateTime // null clears
		}
		if _, ok := raw["reminderDateTime"]; ok {
			t.ReminderDateTime = patch.Reminder
		}
		if patch.ReminderOn != nil {
			t.IsReminderOn = *patch.ReminderOn
		}
		if _, ok := raw["recurrence"]; ok {
			t.Recurrence = patch.Recurrence
		}
		if _, ok := raw["categories"]; ok {
			t.Categories = patch.Categories
		}
		if patch.Status != nil {
			t.Status = *patch.Status
			t.CompletedDateTime = nil
			if t.Status == "completed" {
				t.CompletedDateTime = &graph.DateTimeTimeZone{DateTime: "2026-12-19T00:00:00.0000000", TimeZone: "UTC"}
			}
		}
	}
	switch {
	case method == http.MethodPost && len(parts) == 5:
		f.nextID++
		t := graph.Task{ID: fmt.Sprintf("T-new%d", f.nextID), Status: "notStarted", Importance: "normal", CreatedDateTime: "2026-12-19T00:00:00Z"}
		apply(&t)
		f.tasks[listID] = append(f.tasks[listID], t)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(t)
	case method == http.MethodPatch && len(parts) == 6:
		i := find(parts[5])
		if i < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		apply(&f.tasks[listID][i])
		json.NewEncoder(w).Encode(f.tasks[listID][i])
	case method == http.MethodDelete && len(parts) == 6:
		i := find(parts[5])
		if i < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		f.tasks[listID] = append(f.tasks[listID][:i], f.tasks[listID][i+1:]...)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

// writes returns the non-GET calls made.
func (f *fakeGraph) writes() []string {
	var out []string
	for _, c := range f.calls {
		if !strings.HasPrefix(c, "GET ") {
			out = append(out, c)
		}
	}
	return out
}

// writeList handles POST /me/todo/lists and PATCH/DELETE /me/todo/lists/{id}.
func (f *fakeGraph) writeList(w http.ResponseWriter, method string, parts []string, body []byte) {
	var in struct {
		DisplayName string `json:"displayName"`
	}
	json.Unmarshal(body, &in)
	switch {
	case method == http.MethodPost && len(parts) == 3:
		f.nextID++
		l := graph.TaskList{ID: fmt.Sprintf("L-new%d", f.nextID), DisplayName: in.DisplayName, WellknownListName: "none", IsOwner: true}
		f.lists = append(f.lists, l)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(l)
		return
	case len(parts) == 4:
		for i, l := range f.lists {
			if l.ID != parts[3] {
				continue
			}
			if method == http.MethodPatch {
				f.lists[i].DisplayName = in.DisplayName
				json.NewEncoder(w).Encode(f.lists[i])
			} else {
				f.lists = append(f.lists[:i], f.lists[i+1:]...)
				delete(f.tasks, l.ID)
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusBadRequest)
}

// writeStep handles POST/PATCH/DELETE on a task's checklistItems.
func (f *fakeGraph) writeStep(w http.ResponseWriter, method string, parts []string, body []byte) {
	taskID := parts[5]
	var in struct {
		DisplayName *string `json:"displayName"`
		IsChecked   *bool   `json:"isChecked"`
	}
	json.Unmarshal(body, &in)
	items := f.steps[taskID]
	switch {
	case method == http.MethodPost && len(parts) == 7:
		f.nextID++
		it := graph.ChecklistItem{ID: fmt.Sprintf("S-new%d", f.nextID)}
		if in.DisplayName != nil {
			it.DisplayName = *in.DisplayName
		}
		if in.IsChecked != nil {
			it.IsChecked = *in.IsChecked
		}
		f.steps[taskID] = append(items, it)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(it)
		return
	case len(parts) == 8:
		for i, it := range items {
			if it.ID != parts[7] {
				continue
			}
			if method == http.MethodPatch {
				if in.DisplayName != nil {
					items[i].DisplayName = *in.DisplayName
				}
				if in.IsChecked != nil {
					items[i].IsChecked = *in.IsChecked
				}
				json.NewEncoder(w).Encode(items[i])
			} else {
				f.steps[taskID] = append(items[:i], items[i+1:]...)
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusBadRequest)
}

// body returns the n-th write request body decoded as JSON.
func (f *fakeGraph) body(t *testing.T, n int) map[string]any {
	t.Helper()
	var m map[string]any
	if n >= len(f.bodies) {
		t.Fatalf("only %d write(s): %v", len(f.bodies), f.writes())
	}
	json.Unmarshal([]byte(f.bodies[n]), &m)
	return m
}
