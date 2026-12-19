package graph

import (
	"context"
	"encoding/json"
	"net/url"
)

// TaskList is a Microsoft To Do list (Graph todoTaskList).
type TaskList struct {
	ID                string `json:"id"`
	DisplayName       string `json:"displayName"`
	IsOwner           bool   `json:"isOwner"`
	IsShared          bool   `json:"isShared"`
	WellknownListName string `json:"wellknownListName"` // none | defaultList | flaggedEmails
}

// DateTimeTimeZone is Graph's dateTimeTimeZone.
type DateTimeTimeZone struct {
	DateTime string `json:"dateTime"` // e.g. 2026-12-20T00:00:00.0000000
	TimeZone string `json:"timeZone"`
}

// ItemBody is a task's note.
type ItemBody struct {
	Content     string `json:"content"`
	ContentType string `json:"contentType"` // text | html
}

// Task is a Microsoft To Do task (Graph todoTask).
type Task struct {
	ID                   string            `json:"id"`
	Title                string            `json:"title"`
	Status               string            `json:"status"`     // notStarted | inProgress | completed | waitingOnOthers | deferred
	Importance           string            `json:"importance"` // low | normal | high
	IsReminderOn         bool              `json:"isReminderOn"`
	CreatedDateTime      string            `json:"createdDateTime"`
	LastModifiedDateTime string            `json:"lastModifiedDateTime"`
	CompletedDateTime    *DateTimeTimeZone `json:"completedDateTime"`
	DueDateTime          *DateTimeTimeZone `json:"dueDateTime"`
	ReminderDateTime     *DateTimeTimeZone `json:"reminderDateTime"`
	Body                 *ItemBody         `json:"body"`
	Categories           []string          `json:"categories"`
	HasAttachments       bool              `json:"hasAttachments"`
	Recurrence           json.RawMessage   `json:"recurrence"`
}

// ChecklistItem is a step within a task.
type ChecklistItem struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	IsChecked   bool   `json:"isChecked"`
}

type page[T any] struct {
	Value    []T    `json:"value"`
	NextLink string `json:"@odata.nextLink"`
}

// getAll follows @odata.nextLink until every page has been read, or limit items
// have been collected (limit <= 0 means no limit).
func getAll[T any](ctx context.Context, c *Client, path string, limit int) ([]T, error) {
	var all []T
	for path != "" {
		var p page[T]
		if err := c.do(ctx, "GET", path, nil, &p); err != nil {
			return nil, err
		}
		all = append(all, p.Value...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		path = p.NextLink
	}
	return all, nil
}

// Lists returns all of the user's task lists.
func (c *Client) Lists(ctx context.Context) ([]TaskList, error) {
	return getAll[TaskList](ctx, c, "/me/todo/lists", 0)
}

// TaskQuery narrows Tasks.
type TaskQuery struct {
	Filter string // OData $filter, e.g. "status ne 'completed'"
	Limit  int    // stop after this many tasks (0 = all)
}

// Tasks returns tasks in a list.
func (c *Client) Tasks(ctx context.Context, listID string, q TaskQuery) ([]Task, error) {
	v := url.Values{}
	if q.Filter != "" {
		v.Set("$filter", q.Filter)
	}
	if q.Limit > 0 && q.Limit < 100 {
		v.Set("$top", itoa(q.Limit))
	}
	path := "/me/todo/lists/" + url.PathEscape(listID) + "/tasks"
	if len(v) > 0 {
		path += "?" + v.Encode()
	}
	return getAll[Task](ctx, c, path, q.Limit)
}

// Task returns one task.
func (c *Client) Task(ctx context.Context, listID, taskID string) (*Task, error) {
	var t Task
	err := c.do(ctx, "GET", "/me/todo/lists/"+url.PathEscape(listID)+"/tasks/"+url.PathEscape(taskID), nil, &t)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ChecklistItems returns a task's steps.
func (c *Client) ChecklistItems(ctx context.Context, listID, taskID string) ([]ChecklistItem, error) {
	return getAll[ChecklistItem](ctx, c,
		"/me/todo/lists/"+url.PathEscape(listID)+"/tasks/"+url.PathEscape(taskID)+"/checklistItems", 0)
}

// Raw performs an arbitrary request and returns the decoded JSON body (for `todo api`).
func (c *Client) Raw(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var out json.RawMessage
	if err := c.do(ctx, method, path, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
