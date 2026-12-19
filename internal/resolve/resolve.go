// Package resolve turns user-supplied list and task references into Graph IDs.
//
// Lists match by ID, exact name (case-insensitive), or a unique case-insensitive
// name prefix. Tasks match by full ID or by row number from the last `todo ls`.
// Ambiguity is always an error listing the candidates; nothing is guessed.
package resolve

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/state"
)

// List finds ref among lists. An empty ref means the default list: the
// configured defaultName if set, otherwise To Do's built-in default list.
func List(lists []graph.TaskList, ref, defaultName string) (*graph.TaskList, error) {
	if ref == "" {
		if defaultName != "" {
			l, err := List(lists, defaultName, "")
			if err != nil {
				return nil, apperr.Wrap(apperr.From(err).Code, err, "configured default_list %q", defaultName)
			}
			return l, nil
		}
		for i := range lists {
			if lists[i].WellknownListName == "defaultList" {
				return &lists[i], nil
			}
		}
		return nil, apperr.New(apperr.CodeNotFound, "no default list found; pass a list name")
	}

	for i := range lists {
		if lists[i].ID == ref {
			return &lists[i], nil
		}
	}
	var exact, prefix []*graph.TaskList
	lower := strings.ToLower(ref)
	for i := range lists {
		name := strings.ToLower(lists[i].DisplayName)
		switch {
		case name == lower:
			exact = append(exact, &lists[i])
		case strings.HasPrefix(name, lower):
			prefix = append(prefix, &lists[i])
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0], nil
	case len(exact) > 1:
		return nil, ambiguous(ref, exact)
	case len(prefix) == 1:
		return prefix[0], nil
	case len(prefix) > 1:
		return nil, ambiguous(ref, prefix)
	}
	return nil, apperr.New(apperr.CodeNotFound, "no list matches %q (run `todo lists`)", ref)
}

func ambiguous(ref string, ls []*graph.TaskList) error {
	names := make([]string, len(ls))
	for i, l := range ls {
		names[i] = fmt.Sprintf("%q (%s)", l.DisplayName, l.ID)
	}
	return apperr.New(apperr.CodeAmbiguous, "list %q is ambiguous; matches %s", ref, strings.Join(names, ", "))
}

// TaskRef is a task reference resolved as far as local information allows.
// ListID is empty when the caller must fall back to a list (flag or default).
type TaskRef struct {
	ID     string
	ListID string
}

// Task resolves a task reference using the local state. A number is a row from
// the last human `todo ls`; anything else is taken as a task ID.
func Task(ref string, st *state.State) (TaskRef, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return TaskRef{}, apperr.New(apperr.CodeUsage, "empty task reference")
	}
	if n, err := strconv.Atoi(ref); err == nil {
		if len(st.Rows) == 0 {
			return TaskRef{}, apperr.New(apperr.CodeNotFound,
				"no numbered listing to use row %d from; run `todo ls` first or pass the task ID", n)
		}
		if n < 1 || n > len(st.Rows) {
			return TaskRef{}, apperr.New(apperr.CodeNotFound,
				"row %d is out of range; the last `todo ls` showed %d task(s)", n, len(st.Rows))
		}
		r := st.Rows[n-1]
		return TaskRef{ID: r.ID, ListID: r.ListID}, nil
	}
	return TaskRef{ID: ref, ListID: st.Known[ref]}, nil
}
