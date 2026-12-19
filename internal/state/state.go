// Package state keeps small local caches in the user cache dir:
//   - the row numbers printed by the last human `todo ls`, so `todo done 2` works
//   - which list each recently seen task belongs to, so a bare task ID resolves
//     without the caller naming its list
//
// It is a convenience cache: losing it only means refs need -l or a fresh `ls`.
package state

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// maxKnown caps the task index; past it the index restarts from the latest batch.
const maxKnown = 5000

// Row is one numbered row from the last listing.
type Row struct {
	ID     string `json:"id"`
	ListID string `json:"list_id"`
	Title  string `json:"title,omitempty"` // for shell completion
}

// State is the persisted cache.
type State struct {
	RowsAt time.Time         `json:"rows_at"`
	Rows   []Row             `json:"rows"`
	Known  map[string]string `json:"known"` // task ID → list ID
}

// Dir returns the cache directory. TODO_CACHE_DIR overrides it.
func Dir() (string, error) {
	if d := os.Getenv("TODO_CACHE_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "microsoft-todo-cli"), nil
}

func path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "state.json"), nil
}

// Load reads the cache. A missing or corrupt file yields an empty State.
func Load() *State {
	s := &State{Known: map[string]string{}}
	p, err := path()
	if err != nil {
		return s
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return s
	}
	if json.Unmarshal(data, s) != nil {
		return &State{Known: map[string]string{}}
	}
	if s.Known == nil {
		s.Known = map[string]string{}
	}
	return s
}

// Remember records task→list mappings.
func (s *State) Remember(rows []Row) {
	if len(s.Known)+len(rows) > maxKnown {
		s.Known = map[string]string{}
	}
	for _, r := range rows {
		s.Known[r.ID] = r.ListID
	}
}

// Forget drops a task from the index (e.g. after deletion).
func (s *State) Forget(id string) { delete(s.Known, id) }

// Replace points the index and any numbered row at a task's new ID, after a
// move gave it one.
func (s *State) Replace(oldID, newID, newListID string) {
	delete(s.Known, oldID)
	s.Known[newID] = newListID
	for i := range s.Rows {
		if s.Rows[i].ID == oldID {
			s.Rows[i].ID, s.Rows[i].ListID = newID, newListID
		}
	}
}

// SetRows replaces the numbered rows and remembers them.
func (s *State) SetRows(rows []Row, now time.Time) {
	s.Rows = rows
	s.RowsAt = now
	s.Remember(rows)
}

// Save writes the cache atomically. Errors are returned but callers usually
// ignore them: the cache is best-effort.
func (s *State) Save() error {
	p, err := path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".state-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// Exists reports whether a cache file is present (for diagnostics).
func Exists() bool {
	p, err := path()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return !errors.Is(err, fs.ErrNotExist)
}
