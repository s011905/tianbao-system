package main

import (
	"encoding/json"
	"github.com/xuri/excelize/v2"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestExportMissingStyleAndAdaptiveSize(t *testing.T) {
	_, admin := setup(t)
	a := admin.create("export_style_owner", "reporter")
	p := sample()
	data := p["data"].(M)
	data["x_amount"] = 0
	data["x_remark"] = strings.Repeat("长文本内容", 35) + "\n第二行说明"
	a.ask(200, "save", p)
	f, e := excelize.OpenReader(admin.request("export", nil).Body)
	check(e)
	defer f.Close()
	rows, e := f.GetRows("填报总表")
	check(e)
	if rows[1][6] != "0" || rows[1][8] != "/" || rows[1][9] != "/" {
		t.Fatal(rows[1])
	}
	for _, cell := range []string{"A1", "J1", "A2", "I2", "K2", "U2"} {
		id, e := f.GetCellStyle("填报总表", cell)
		check(e)
		style, e := f.GetStyle(id)
		check(e)
		if style.Alignment == nil || style.Alignment.Horizontal != "center" || style.Alignment.Vertical != "center" || !style.Alignment.WrapText || len(style.Border) != 4 {
			t.Fatalf("%s style=%+v", cell, style)
		}
	}
	narrow, e := f.GetColWidth("填报总表", "C")
	check(e)
	wide, e := f.GetColWidth("填报总表", "K")
	check(e)
	height, e := f.GetRowHeight("填报总表", 2)
	check(e)
	if wide <= narrow || height <= 24 {
		t.Fatal(narrow, wide, height)
	}
	if strings.Count(rows[1][10], "长文本内容") != 35 {
		t.Fatal("long text truncated")
	}
}

func TestNewLossReasonsAndPreserveExisting(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("loss_reason_owner", "reporter")
	p := sample()
	p["data"].(M)["x_date"] = time.Now().In(cn).AddDate(0, 0, -1).Format("2006-01-02")
	r := a.ask(200, "save", p)
	r = a.ask(200, "submit", r)
	version := 0
	for _, reason := range lossReasons {
		a.ask(200, "outcome", M{"id": r["id"], "version": version, "result": "lost", "lossReason": reason})
		version++
	}
	for _, reason := range []string{"报价偏离", "技术标未入围", "资信不满足", "未知原因"} {
		a.ask(400, "outcome", M{"id": r["id"], "version": version, "result": "lost", "lossReason": reason})
	}
	_, e := s.db.Exec("UPDATE report_outcomes SET loss_reason='报价偏离' WHERE report_id=?", r["id"])
	check(e)
	var raw string
	check(s.db.QueryRow("SELECT fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	fields = append(fields, field{Key: "x_test_legacy_reason", Label: "未中标原因", Type: "select", Options: []string{"报价偏离", "技术标未入围", "资信不满足"}})
	_, e = s.db.Exec("INSERT INTO forms VALUES(2,?,1,?)", marshal(fields), now())
	check(e)
	_, e = s.db.Exec("DELETE FROM app_migrations WHERE name='loss-reasons-v3'")
	check(e)
	upgradeLossReasons(s.db)
	var reason string
	check(s.db.QueryRow("SELECT loss_reason FROM report_outcomes WHERE report_id=?", r["id"]).Scan(&reason))
	if reason != "报价偏离" {
		t.Fatal("old reason changed")
	}
	session := admin.ask(200, "session", nil)
	if session["version"] != 3.0 {
		t.Fatal(session)
	}
	for _, item := range session["fields"].([]any) {
		f := item.(M)
		if f["label"] == "未中标原因" {
			var options []string
			check(json.Unmarshal([]byte(marshal(f["options"])), &options))
			if !reflect.DeepEqual(options, lossReasons) {
				t.Fatal(options)
			}
		}
	}
	upgradeLossReasons(s.db)
	var v int
	check(s.db.QueryRow("SELECT max(version) FROM forms").Scan(&v))
	if v != 3 {
		t.Fatal("migration repeated")
	}
}
