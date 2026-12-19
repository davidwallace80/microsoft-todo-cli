package graph

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
)

type staticToken string

func (s staticToken) Token(context.Context) (string, error) { return string(s), nil }

type failingToken struct{ err error }

func (f failingToken) Token(context.Context) (string, error) { return "", f.err }

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *[]time.Duration) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c := New(staticToken("tok"))
	c.BaseURL = srv.URL
	var waits []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	return c, &waits
}

func code(err error) string { return apperr.From(err).Code }

func TestMeSendsTokenAndDecodes(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		if r.URL.Path != "/me" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Write([]byte(`{"id":"1","displayName":"Ann","userPrincipalName":"ann@outlook.com"}`))
	})
	u, err := c.Me(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.DisplayName != "Ann" || u.UserPrincipalName != "ann@outlook.com" {
		t.Errorf("got %+v", u)
	}
}

func TestRetriesHonourRetryAfter(t *testing.T) {
	calls := 0
	c, waits := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"id":"1"}`))
	})
	if _, err := c.Me(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Errorf("calls = %d, want 3", calls)
	}
	if len(*waits) != 2 || (*waits)[0] != 7*time.Second {
		t.Errorf("waits = %v", *waits)
	}
}

func TestRetryAfterIsCapped(t *testing.T) {
	calls := 0
	c, waits := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{}`))
	})
	if _, err := c.Me(context.Background()); err != nil {
		t.Fatal(err)
	}
	if (*waits)[0] != c.MaxBackoff {
		t.Errorf("wait = %v, want cap %v", (*waits)[0], c.MaxBackoff)
	}
}

func TestGivesUpAfterMaxRetries(t *testing.T) {
	calls := 0
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
	})
	_, err := c.Me(context.Background())
	if code(err) != apperr.CodeUnavailable {
		t.Errorf("code = %q, want unavailable (%v)", code(err), err)
	}
	if calls != c.MaxRetries+1 {
		t.Errorf("calls = %d", calls)
	}
}

func TestStatusMapping(t *testing.T) {
	tests := []struct {
		status int
		want   string
		exit   int
	}{
		{http.StatusUnauthorized, apperr.CodeAuthRequired, apperr.ExitAuthRequired},
		{http.StatusNotFound, apperr.CodeNotFound, apperr.ExitNotFound},
		{http.StatusForbidden, apperr.CodeError, apperr.ExitError},
		{http.StatusBadRequest, apperr.CodeError, apperr.ExitError},
		{http.StatusInternalServerError, apperr.CodeUnavailable, apperr.ExitUnavailable},
	}
	for _, tt := range tests {
		c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tt.status)
			w.Write([]byte(`{"error":{"code":"X","message":"boom"}}`))
		})
		_, err := c.Me(context.Background())
		e := apperr.From(err)
		if e.Code != tt.want || e.Exit() != tt.exit {
			t.Errorf("status %d: code=%q exit=%d, want %q/%d", tt.status, e.Code, e.Exit(), tt.want, tt.exit)
		}
	}
}

func TestTokenErrorPassesThrough(t *testing.T) {
	c := New(failingToken{apperr.AuthRequired(errors.New("no account"))})
	c.BaseURL = "http://127.0.0.1:0"
	_, err := c.Me(context.Background())
	if code(err) != apperr.CodeAuthRequired {
		t.Errorf("code = %q", code(err))
	}
}

func TestPostRetriesOnlyOn429(t *testing.T) {
	calls := 0
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	_, err := c.CreateTask(context.Background(), "L", TaskInput{Title: ptr("x")})
	if calls != 1 || code(err) != apperr.CodeUnavailable {
		t.Errorf("POST after 503: calls=%d code=%q", calls, code(err))
	}

	calls = 0
	c, _ = newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"id":"T1","title":"x"}`))
	})
	task, err := c.CreateTask(context.Background(), "L", TaskInput{Title: ptr("x")})
	if err != nil || calls != 2 || task.ID != "T1" {
		t.Errorf("POST after 429: calls=%d err=%v", calls, err)
	}
}

func TestTaskInputJSON(t *testing.T) {
	tests := []struct {
		in   TaskInput
		want string
	}{
		{TaskInput{Title: ptr("a")}, `{"title":"a"}`},
		{TaskInput{ClearDue: true}, `{"dueDateTime":null}`},
		{TaskInput{Due: &DateTimeTimeZone{DateTime: "2026-12-19T13:00:00", TimeZone: "UTC"}},
			`{"dueDateTime":{"dateTime":"2026-12-19T13:00:00","timeZone":"UTC"}}`},
		{TaskInput{Note: ptr("")}, `{"body":{"content":"","contentType":"text"}}`},
		{TaskInput{Importance: ptr("high"), Status: ptr("completed")}, `{"importance":"high","status":"completed"}`},
	}
	for _, tt := range tests {
		b, _ := json.Marshal(tt.in.body())
		if string(b) != tt.want {
			t.Errorf("got %s, want %s", b, tt.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }
