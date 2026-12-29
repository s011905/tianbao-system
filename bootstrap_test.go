package main

import (
	"encoding/json"
	"testing"
)

func TestPublicReleaseTemplate(t *testing.T) {
	t.Setenv("INITIAL_TEMPLATE", "release")
	s := start(t.TempDir(), "", testPassword)
	defer s.db.Close()
	var count int
	check(s.db.QueryRow("SELECT count(*) FROM reports").Scan(&count))
	if count != 0 {
		t.Fatal("release contains records")
	}
	var raw string
	check(s.db.QueryRow("SELECT fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	unit, head, loss := false, false, false
	for _, f := range fields {
		if f.Key == "x_unit" {
			unit = f.Type == "select" && len(f.Options) == 23
		}
		if f.Label == "隶属总部" {
			head = f.Type == "select" && len(f.Options) == 8
		}
		if resultKind(f.Label) == "loss" {
			loss = f.Type == "select" && len(f.Options) == 7
		}
	}
	if !unit || !head || !loss {
		t.Fatal("release template mismatch")
	}
}
