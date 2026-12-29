package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestOrganizationOptionsValidation(t *testing.T) {
	_, admin := setup(t)
	a := admin.create("organization_owner", "reporter")
	if len(organizations.Units) != 23 || len(organizations.Headquarters) != 8 {
		t.Fatal("option count")
	}
	s := a.ask(200, "session", nil)
	fields := s["fields"].([]any)
	seen := map[string]bool{}
	for _, entry := range fields {
		f := entry.(M)
		if f["label"] == "所属单元" || f["label"] == "隶属总部" {
			if f["type"] != "select" {
				t.Fatal(f)
			}
			seen[f["label"].(string)] = true
		}
	}
	if len(seen) != 2 {
		t.Fatal(seen)
	}
	for _, u := range organizations.Units {
		p := sample()
		p["data"].(M)["x_unit"] = u
		p["data"].(M)["x_headquarters"] = organizations.Headquarters[0]
		a.ask(200, "save", p)
	}
	for _, h := range organizations.Headquarters {
		p := sample()
		p["data"].(M)["x_headquarters"] = h
		a.ask(200, "save", p)
	}
	for key, value := range map[string]string{"x_unit": "未知单元", "x_headquarters": "未知总部"} {
		p := sample()
		p["data"].(M)[key] = value
		a.ask(400, "save", p)
	}
}

func TestOrganizationUpgradeRetainsHistory(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("legacy_org_owner", "reporter")
	r := a.ask(200, "save", sample())
	var raw string
	check(s.db.QueryRow("SELECT fields FROM forms WHERE version=1").Scan(&raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	for i := range fields {
		if fields[i].Label == "所属单元" || fields[i].Label == "隶属总部" {
			fields[i].Type = "text"
			fields[i].Options = nil
		}
	}
	_, e := s.db.Exec("UPDATE forms SET fields=? WHERE version=1", marshal(fields))
	check(e)
	_, e = s.db.Exec("UPDATE reports SET payload=json_set(payload,'$.x_unit','历史单元') WHERE id=?", r["id"])
	check(e)
	var original string
	check(s.db.QueryRow("SELECT payload FROM reports WHERE id=?", r["id"]).Scan(&original))
	_, e = s.db.Exec("DELETE FROM app_migrations WHERE name='organization-options-v1'")
	check(e)
	upgradeOrganizations(s.db)
	session := a.ask(200, "session", nil)
	if session["version"] != 2.0 {
		t.Fatal(session)
	}
	var old string
	check(s.db.QueryRow("SELECT fields FROM forms WHERE version=1").Scan(&old))
	if old != marshal(fields) {
		t.Fatal("historical schema overwritten")
	}
	var after string
	check(s.db.QueryRow("SELECT payload FROM reports WHERE id=?", r["id"]).Scan(&after))
	if after != original {
		t.Fatal("historical payload overwritten")
	}
	for _, entry := range session["fields"].([]any) {
		f := entry.(M)
		var options []string
		if f["label"] == "所属单元" {
			options = organizations.Units
		} else if f["label"] == "隶属总部" {
			options = organizations.Headquarters
		} else {
			continue
		}
		var got []string
		check(json.Unmarshal([]byte(marshal(f["options"])), &got))
		if !reflect.DeepEqual(got, options) {
			t.Fatal(f)
		}
	}
	upgradeOrganizations(s.db)
	var v int
	check(s.db.QueryRow("SELECT max(version) FROM forms").Scan(&v))
	if v != 2 {
		t.Fatal("migration repeated")
	}
}
