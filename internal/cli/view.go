package cli

import (
	"strings"
	"time"

	"github.com/davidwallace80/microsoft-todo-cli/internal/dates"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/recur"
)

// TaskView is the JSON shape of a task. Field names are part of the agent
// contract: add fields freely, but don't rename or remove them.
type TaskView struct {
	ID            string      `json:"id"`
	ListID        string      `json:"list_id"`
	List          string      `json:"list"`
	Title         string      `json:"title"`
	Status        string      `json:"status"`
	Completed     bool        `json:"completed"`
	Important     bool        `json:"important"`
	Due           *string     `json:"due"`            // YYYY-MM-DD, local
	CompletedDate *string     `json:"completed_date"` // YYYY-MM-DD
	Reminder      *string     `json:"reminder"`       // RFC 3339, local
	Recurring     bool        `json:"recurring"`
	Repeat        *string     `json:"repeat"` // e.g. "weekly on Mon", "every 2 days"
	Note          *string     `json:"note"`
	Categories    []string    `json:"categories"`
	Created       string      `json:"created"`
	Modified      string      `json:"modified"`
	Steps         *[]StepView `json:"steps,omitempty"` // only from `show`
}

// StepView is a checklist item.
type StepView struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Checked bool   `json:"checked"`
}

// ListView is the JSON shape of a list.
type ListView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`       // default | flagged_emails | custom
	IsDefault bool   `json:"is_default"` // the list todo uses when none is given
	IsOwner   bool   `json:"is_owner"`
	IsShared  bool   `json:"is_shared"`
}

func listView(l graph.TaskList, isDefault bool) ListView {
	kind := "custom"
	switch l.WellknownListName {
	case "defaultList":
		kind = "default"
	case "flaggedEmails":
		kind = "flagged_emails"
	}
	return ListView{ID: l.ID, Name: l.DisplayName, Kind: kind, IsDefault: isDefault, IsOwner: l.IsOwner, IsShared: l.IsShared}
}

func taskView(t graph.Task, l graph.TaskList, loc *time.Location) TaskView {
	v := TaskView{
		ID:         t.ID,
		ListID:     l.ID,
		List:       l.DisplayName,
		Title:      t.Title,
		Status:     t.Status,
		Completed:  t.Status == "completed",
		Important:  t.Importance == "high",
		Recurring:  t.Recurrence != nil,
		Categories: t.Categories,
		Created:    t.CreatedDateTime,
		Modified:   t.LastModifiedDateTime,
	}
	if t.Recurrence != nil {
		r := recur.Describe(t.Recurrence)
		v.Repeat = &r
	}
	if v.Categories == nil {
		v.Categories = []string{}
	}
	if t.DueDateTime != nil {
		if d, err := dates.DateFromGraph(t.DueDateTime.DateTime, t.DueDateTime.TimeZone, loc); err == nil {
			v.Due = &d
		}
	}
	if t.CompletedDateTime != nil {
		// Graph records completion as a date at midnight UTC; take it as-is.
		if d, err := dates.DateFromGraph(t.CompletedDateTime.DateTime, t.CompletedDateTime.TimeZone, time.UTC); err == nil {
			v.CompletedDate = &d
		}
	}
	if t.ReminderDateTime != nil && t.IsReminderOn {
		if r, err := dates.FromGraph(t.ReminderDateTime.DateTime, t.ReminderDateTime.TimeZone); err == nil {
			s := r.In(loc).Format(time.RFC3339)
			v.Reminder = &s
		}
	}
	if t.Body != nil {
		if note := strings.TrimSpace(t.Body.Content); note != "" {
			v.Note = &note
		}
	}
	return v
}

func stepViews(items []graph.ChecklistItem) []StepView {
	out := make([]StepView, len(items))
	for i, c := range items {
		out[i] = StepView{ID: c.ID, Title: c.DisplayName, Checked: c.IsChecked}
	}
	return out
}
