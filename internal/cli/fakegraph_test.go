package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"microsoft-todo-cli/internal/graph"
)

// fakeGraph is an in-memory stand-in for the Graph To Do endpoints.
type fakeGraph struct {
	mu    sync.Mutex
	lists []graph.TaskList
	tasks map[string][]graph.Task // list ID → tasks
	steps map[string][]graph.ChecklistItem
	calls []string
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
	}
}

func (f *fakeGraph) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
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
