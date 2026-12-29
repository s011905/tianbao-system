package main

import (
	"database/sql"
	"encoding/json"
)

type organizationOptions struct {
	Units        []string `json:"units"`
	Headquarters []string `json:"headquarters"`
}

var organizations = func() organizationOptions {
	var o organizationOptions
	b, e := assets.ReadFile("organizations.json")
	check(e)
	check(json.Unmarshal(b, &o))
	return o
}()

// Publish a new form version, retaining keys, record payloads and all previous forms.
// The migration runs once; later administrator edits are never overwritten on restart.
func upgradeOrganizations(db *sql.DB) {
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	var done int
	check(tx.QueryRow("SELECT count(*) FROM app_migrations WHERE name='organization-options-v1'").Scan(&done))
	if done > 0 {
		return
	}
	var version int
	var raw string
	check(tx.QueryRow("SELECT version,fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&version, &raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	previous := marshal(fields)
	unit, head := -1, -1
	for i, f := range fields {
		if f.Deleted {
			continue
		}
		if f.Key == "x_unit" || f.Label == "所属单元" {
			unit = i
		}
		if f.Label == "隶属总部" {
			head = i
		}
	}
	if unit < 0 {
		fields = append([]field{{Key: "x_unit_" + random(4), Label: "所属单元", Type: "select"}}, fields...)
		unit = 0
		if head >= 0 {
			head++
		}
	}
	fields[unit].Type = "select"
	fields[unit].Options = append([]string{}, organizations.Units...)
	if head < 0 {
		idx := unit + 1
		fields = append(fields, field{})
		copy(fields[idx+1:], fields[idx:])
		fields[idx] = field{Key: "x_headquarters_" + random(4), Label: "隶属总部", Type: "select"}
		head = idx
	}
	fields[head].Type = "select"
	fields[head].Options = append([]string{}, organizations.Headquarters...)
	if previous != marshal(fields) {
		var admin int
		check(tx.QueryRow("SELECT id FROM users WHERE role='admin' ORDER BY id LIMIT 1").Scan(&admin))
		_, e = tx.Exec("INSERT INTO forms VALUES(?,?,?,?)", version+1, marshal(fields), admin, now())
		check(e)
	}
	_, e = tx.Exec("INSERT INTO app_migrations VALUES('organization-options-v1')")
	check(e)
	check(tx.Commit())
}

// Merge only the specified unit choices; do not alter record values or other fields.
func mergeCityConstructionOptions(db *sql.DB) {
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	var done int
	check(tx.QueryRow("SELECT count(*) FROM app_migrations WHERE name='organization-unit-merge-v2'").Scan(&done))
	if done > 0 {
		return
	}
	var version int
	var raw string
	check(tx.QueryRow("SELECT version,fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&version, &raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	before := marshal(fields)
	for i := range fields {
		f := &fields[i]
		if f.Deleted || (f.Key != "x_unit" && f.Label != "所属单元") {
			continue
		}
		choices := []string{}
		seenMerged := false
		for _, s := range f.Options {
			if s == "太仓水利" {
				continue
			}
			if s == "中亿丰城建市政" || s == "中亿丰城建水利" || s == "中亿丰城建" {
				if seenMerged {
					continue
				}
				s = "中亿丰城建"
				seenMerged = true
			}
			choices = append(choices, s)
		}
		f.Options = choices
	}
	if marshal(fields) != before {
		var admin int
		check(tx.QueryRow("SELECT id FROM users WHERE role='admin' ORDER BY id LIMIT 1").Scan(&admin))
		_, e = tx.Exec("INSERT INTO forms VALUES(?,?,?,?)", version+1, marshal(fields), admin, now())
		check(e)
	}
	_, e = tx.Exec("INSERT INTO app_migrations VALUES('organization-unit-merge-v2')")
	check(e)
	check(tx.Commit())
}
