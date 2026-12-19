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
	Recurrence           *Recurrence       `json:"recurrence"`
}

// Recurrence is Graph's patternedRecurrence.
type Recurrence struct {
	Pattern RecurrencePattern `json:"pattern"`
	Range   RecurrenceRange   `json:"range"`
}

// RecurrencePattern says how often a task repeats.
type RecurrencePattern struct {
	Type           string   `json:"type"` // daily | weekly | absoluteMonthly | relativeMonthly | absoluteYearly | relativeYearly
	Interval       int      `json:"interval"`
	DaysOfWeek     []string `json:"daysOfWeek,omitempty"` // sunday..saturday
	DayOfMonth     int      `json:"dayOfMonth,omitempty"`
	Month          int      `json:"month,omitempty"`
	FirstDayOfWeek string   `json:"firstDayOfWeek,omitempty"`
	Index          string   `json:"index,omitempty"` // first..last, for relative patterns
}

// RecurrenceRange says when repeating starts and ends.
type RecurrenceRange struct {
	Type                string `json:"type"` // noEnd | endDate | numbered
	StartDate           string `json:"startDate"`
	EndDate             string `json:"endDate,omitempty"`             // for endDate
	NumberOfOccurrences int    `json:"numberOfOccurrences,omitempty"` // for numbered
	RecurrenceTimeZone  string `json:"recurrenceTimeZone,omitempty"`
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

// TaskInput is a partial task for create/update. Nil fields are left alone.
type TaskInput struct {
	Title           *string
	Status          *string   // notStarted | completed | ...
	Importance      *string   // normal | high
	Note            *string   // "" clears the note
	Body            *ItemBody // a note with its content type (overrides Note); used when copying
	Categories      *[]string // replaces all categories; empty slice clears
	Due             *DateTimeTimeZone
	ClearDue        bool
	Reminder        *DateTimeTimeZone // sets isReminderOn too
	ClearReminder   bool
	Recurrence      *Recurrence
	ClearRecurrence bool
}

func (in TaskInput) body() map[string]any {
	b := map[string]any{}
	if in.Title != nil {
		b["title"] = *in.Title
	}
	if in.Status != nil {
		b["status"] = *in.Status
	}
	if in.Importance != nil {
		b["importance"] = *in.Importance
	}
	if in.Body != nil {
		b["body"] = in.Body
	} else if in.Note != nil {
		b["body"] = ItemBody{Content: *in.Note, ContentType: "text"}
	}
	if in.Categories != nil {
		cats := *in.Categories
		if cats == nil {
			cats = []string{}
		}
		b["categories"] = cats
	}
	if in.Due != nil {
		b["dueDateTime"] = in.Due
	} else if in.ClearDue {
		b["dueDateTime"] = nil
	}
	if in.Reminder != nil {
		b["reminderDateTime"] = in.Reminder
		b["isReminderOn"] = true
	} else if in.ClearReminder {
		b["reminderDateTime"] = nil
		b["isReminderOn"] = false
	}
	if in.Recurrence != nil {
		b["recurrence"] = in.Recurrence
	} else if in.ClearRecurrence {
		b["recurrence"] = nil
	}
	return b
}

func taskPath(listID, taskID string) string {
	p := "/me/todo/lists/" + url.PathEscape(listID) + "/tasks"
	if taskID != "" {
		p += "/" + url.PathEscape(taskID)
	}
	return p
}

// CreateTask adds a task to a list.
func (c *Client) CreateTask(ctx context.Context, listID string, in TaskInput) (*Task, error) {
	var t Task
	if err := c.do(ctx, "POST", taskPath(listID, ""), in.body(), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// UpdateTask patches a task and returns the updated task.
func (c *Client) UpdateTask(ctx context.Context, listID, taskID string, in TaskInput) (*Task, error) {
	var t Task
	if err := c.do(ctx, "PATCH", taskPath(listID, taskID), in.body(), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// DeleteTask removes a task.
func (c *Client) DeleteTask(ctx context.Context, listID, taskID string) error {
	return c.do(ctx, "DELETE", taskPath(listID, taskID), nil, nil)
}

// CreateList adds a task list.
func (c *Client) CreateList(ctx context.Context, name string) (*TaskList, error) {
	var l TaskList
	if err := c.do(ctx, "POST", "/me/todo/lists", map[string]string{"displayName": name}, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

// DeleteList removes a task list and all its tasks.
func (c *Client) DeleteList(ctx context.Context, listID string) error {
	return c.do(ctx, "DELETE", "/me/todo/lists/"+url.PathEscape(listID), nil, nil)
}

func stepPath(listID, taskID, stepID string) string {
	p := taskPath(listID, taskID) + "/checklistItems"
	if stepID != "" {
		p += "/" + url.PathEscape(stepID)
	}
	return p
}

// CreateChecklistItem adds a step to a task.
func (c *Client) CreateChecklistItem(ctx context.Context, listID, taskID, title string, checked bool) (*ChecklistItem, error) {
	body := map[string]any{"displayName": title}
	if checked {
		body["isChecked"] = true
	}
	var item ChecklistItem
	if err := c.do(ctx, "POST", stepPath(listID, taskID, ""), body, &item); err != nil {
		return nil, err
	}
	return &item, nil
}

// StepInput is a partial step update. Nil fields are left alone.
type StepInput struct {
	Title   *string
	Checked *bool
}

// UpdateChecklistItem changes a step.
func (c *Client) UpdateChecklistItem(ctx context.Context, listID, taskID, stepID string, in StepInput) (*ChecklistItem, error) {
	b := map[string]any{}
	if in.Title != nil {
		b["displayName"] = *in.Title
	}
	if in.Checked != nil {
		b["isChecked"] = *in.Checked
	}
	var item ChecklistItem
	if err := c.do(ctx, "PATCH", stepPath(listID, taskID, stepID), b, &item); err != nil {
		return nil, err
	}
	return &item, nil
}

// DeleteChecklistItem removes a step.
func (c *Client) DeleteChecklistItem(ctx context.Context, listID, taskID, stepID string) error {
	return c.do(ctx, "DELETE", stepPath(listID, taskID, stepID), nil, nil)
}

// RenameList changes a list's name.
func (c *Client) RenameList(ctx context.Context, listID, name string) (*TaskList, error) {
	var l TaskList
	if err := c.do(ctx, "PATCH", "/me/todo/lists/"+url.PathEscape(listID), map[string]string{"displayName": name}, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

// LinkedResource links a task to something elsewhere, such as the email a
// Flagged Emails task came from.
type LinkedResource struct {
	ID              string `json:"id,omitempty"`
	WebURL          string `json:"webUrl,omitempty"`
	ApplicationName string `json:"applicationName,omitempty"`
	DisplayName     string `json:"displayName,omitempty"`
	ExternalID      string `json:"externalId,omitempty"`
}

// LinkedResources returns a task's links.
func (c *Client) LinkedResources(ctx context.Context, listID, taskID string) ([]LinkedResource, error) {
	return getAll[LinkedResource](ctx, c, taskPath(listID, taskID)+"/linkedResources", 0)
}

// CreateLinkedResource adds a link to a task.
func (c *Client) CreateLinkedResource(ctx context.Context, listID, taskID string, r LinkedResource) error {
	r.ID = ""
	return c.do(ctx, "POST", taskPath(listID, taskID)+"/linkedResources", r, nil)
}
