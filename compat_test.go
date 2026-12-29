package main

import (
	"bytes"
	"encoding/json"
	"github.com/xuri/excelize/v2"
	"reflect"
	"testing"
)

func TestTemplateAndVersionUpgrade(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("alice", "reporter")
	u := admin.ask(200, "session", nil)
	var ff []field
	check(json.Unmarshal([]byte(marshal(u["fields"])), &ff))
	if len(ff) != 11 || !ff[4].Required || !ff[5].Required || !ff[6].Required || ff[6].Min == nil || *ff[6].Min != 0 || !reflect.DeepEqual(ff[5].Options, []string{"公路", "水利", "市政", "港航"}) || !reflect.DeepEqual(ff[0].Options, []string{"自投", "其它1", "其它2"}) {
		t.Fatal(ff)
	}
	r := a.ask(200, "save", sample())
	r = a.ask(200, "submit", r)
	ff[10].Deleted = true
	ff = append(ff, field{Type: "text", Label: "备注", Required: true})
	admin.ask(200, "publish", M{"version": 1, "fields": ff})
	if a.ask(200, "reports", nil)["records"].([]any)[0].(M)["formVersion"] != 1.0 {
		t.Fatal("submitted row modified")
	}
	r["reason"] = "重填"
	r = admin.ask(200, "return", r)
	p := sample()
	p["id"] = r["id"]
	p["version"] = r["version"]
	a.ask(409, "save", p)
	p["formVersion"] = 2
	a.ask(400, "save", p)
	key := a.ask(200, "session", nil)["fields"].([]any)[10].(M)["key"].(string)
	p["data"].(M)[key] = "新的说明"
	p["data"].(M)["x_remark"] = "旧值不能被覆盖"
	r = a.ask(200, "save", p)
	a.ask(200, "submit", r)
	var previous string
	check(s.db.QueryRow("SELECT json_extract(payload,'$.x_remark') FROM reports").Scan(&previous))
	if previous != "备注" {
		t.Fatal("lost historical value")
	}
	f, e := excelize.OpenReader(admin.request("export?status=submitted", nil).Body)
	check(e)
	defer f.Close()
	rows, e := f.GetRows("填报总表")
	check(e)
	if len(rows) != 2 || len(rows[0]) != 21 || rows[1][10] != "新的说明" || rows[1][20] != "2" {
		t.Fatal(rows)
	}
}
func TestFilesAndRevocation(t *testing.T) {
	_, admin := setup(t)
	a := admin.create("alice", "reporter")
	t.Setenv("ALLOWED_EXTENSIONS", "pdf")
	a.ask(400, "upload", []byte("x"))
	t.Setenv("ALLOWED_EXTENSIONS", "txt,pdf")
	a.ask(413, "upload", bytes.Repeat([]byte{'a'}, fileLimit+1))
	a.ask(200, "upload", []byte("x"))
	admin.ask(200, "user", M{"id": 2, "nickname": "用户", "role": "reporter", "version": 1, "disabled": true})
	a.ask(401, "session", nil)
	admin.ask(200, "user", M{"id": 2, "nickname": "用户", "role": "reporter", "version": 2, "disabled": false})
	a.ask(401, "file?id=1", nil)
	a.login("alice").ask(200, "file?id=1", nil)
}
