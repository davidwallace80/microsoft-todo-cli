package config

import (
	"os"
	"testing"
)

func TestSaveLoadAndEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TODO_CONFIG_DIR", dir)
	t.Setenv("TODO_CLIENT_ID", "")
	t.Setenv("TODO_LIST", "")

	c, err := Load()
	if err != nil || c.ClientID != DefaultClientID {
		t.Fatalf("empty load: %+v %v", c, err)
	}
	if err := Save(&Config{ClientID: "abc", DefaultList: "Tasks"}); err != nil {
		t.Fatal(err)
	}
	c, err = Load()
	if err != nil || c.ClientID != "abc" || c.DefaultList != "Tasks" {
		t.Fatalf("after save: %+v %v", c, err)
	}

	t.Setenv("TODO_LIST", "Groceries")
	c, _ = Load()
	if c.DefaultList != "Groceries" {
		t.Errorf("env override: %q", c.DefaultList)
	}
	c, _ = LoadFile()
	if c.DefaultList != "Tasks" {
		t.Errorf("LoadFile should ignore env: %q", c.DefaultList)
	}

	p, _ := Path()
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
}
