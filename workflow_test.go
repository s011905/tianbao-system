package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestWorkflowLegacyFormAndPhases(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("workflow_owner", "reporter")
	b := admin.create("workflow_other", "reporter")
	fields := admin.ask(200, "session", nil)["fields"].([]any)
	for _, label := range []string{"开标结果", "中标价", "合同价", "未中标", "补充说明"} {
		fields = append(fields, M{"label": label, "type": "text"})
	}
	admin.ask(200, "publish", M{"version": 1, "fields": fields})
	var legacyRaw string
	check(s.db.QueryRow("SELECT fields FROM forms WHERE version=2").Scan(&legacyRaw))
	var legacy []field
	check(json.Unmarshal([]byte(legacyRaw), &legacy))
	for i := range legacy {
		if legacy[i].Label == "项目地点" {
			legacy[i].Type = "text"
		}
	}
	legacy = append(legacy, field{Key: "x_legacy_delay", Label: "预后/延期开标时间", Type: "text"})
	_, err := s.db.Exec("UPDATE forms SET fields=? WHERE version=2", marshal(legacy))
	check(err)
	_, e := s.db.Exec("DELETE FROM app_migrations WHERE name='opening-workflow-v2'")
	check(e)
	upgradeWorkflow(s.db)
	session := admin.ask(200, "session", nil)
	if session["version"] != 3.0 {
		t.Fatal(session)
	}
	fields = session["fields"].([]any)
	keys := map[string]string{}
	for _, v := range fields {
		f := v.(M)
		keys[f["label"].(string)] = f["key"].(string)
	}
	if keys["项目地点"] == "" || keys["延期开标时间"] == "" || keys["未中标原因"] == "" {
		t.Fatal(keys)
	}
	p := sample()
	p["formVersion"] = 3
	data := p["data"].(M)
	data["x_date"] = time.Now().In(cn).AddDate(0, 0, -1).Format("2006-01-02")
	data[keys["项目地点"]] = "江苏省 / 苏州市 / 姑苏区"
	data[keys["开标结果"]] = "中标"
	data[keys["补充说明"]] = "禁止提前填写"
	r := a.ask(200, "save", p)
	var payload string
	check(s.db.QueryRow("SELECT payload FROM reports WHERE id=?", r["id"]).Scan(&payload))
	if contains := func() bool {
		var n int
		check(s.db.QueryRow("SELECT count(*) FROM reports WHERE json_extract(payload,?) IS NOT NULL", "$."+keys["开标结果"]).Scan(&n))
		return n > 0
	}(); contains {
		t.Fatal("base save accepted late result")
	}
	r = a.ask(200, "submit", r)
	b.ask(403, "outcome", M{"id": r["id"], "version": 0, "result": "qualified"})
	a.ask(200, "outcome", M{"id": r["id"], "version": 0, "result": "qualified", "data": M{keys["补充说明"]: "开标后填写"}})
	a.ask(400, "outcome", M{"id": r["id"], "version": 1, "result": "qualified", "lossReason": "报价偏离"})
	a.ask(400, "outcome", M{"id": r["id"], "version": 1, "result": "postponed", "postponedDate": "2026-02-30"})
	a.ask(200, "outcome", M{"id": r["id"], "version": 1, "result": "postponed", "postponedDate": time.Now().In(cn).AddDate(0, 0, 2).Format("2006-01-02")})
	record := a.ask(200, "reports", nil)["records"].([]any)[0].(M)
	o := record["outcome"].(M)
	if o["canEdit"] != false || o["result"] != "postponed" {
		t.Fatal(o)
	}
	a.ask(409, "outcome", M{"id": r["id"], "version": 2, "result": "lost", "lossReason": "报价偏离"})
	var before string
	check(s.db.QueryRow("SELECT payload FROM reports WHERE id=?", r["id"]).Scan(&before))
	if before != payload {
		t.Fatal("base payload changed")
	}
	var v int
	check(s.db.QueryRow("SELECT max(version) FROM forms").Scan(&v))
	upgradeWorkflow(s.db)
	var after int
	check(s.db.QueryRow("SELECT max(version) FROM forms").Scan(&after))
	if v != after {
		t.Fatal("migration repeated")
	}
}

func TestLocationHierarchy(t *testing.T) {
	if len(regions.Provinces) != 34 {
		t.Fatal(len(regions.Provinces))
	}
	for text, want := range map[string]bool{"江苏省 / 苏州市 / 姑苏区": true, "北京市 / 北京市 / 东城区": true, "江苏省 / 南京市 / 姑苏区": false, "江苏省 / 苏州市": false, "江苏省 / 苏州市 / 不存在": false} {
		if validLocation(text) != want {
			t.Fatal(text)
		}
	}
	for p := range regions.Provinces {
		hasCity := false
		for c := range regions.Cities {
			if c[:2] == p[:2] {
				hasCity = true
				hasArea := false
				for a := range regions.Counties {
					if a[:4] == c[:4] {
						hasArea = true
					}
				}
				if !hasArea {
					t.Fatal("city without districts", c)
				}
			}
		}
		if !hasCity {
			t.Fatal("province without cities", p)
		}
	}
	if reflect.DeepEqual(regions.Cities, regions.Counties) {
		t.Fatal("invalid hierarchy")
	}
}
