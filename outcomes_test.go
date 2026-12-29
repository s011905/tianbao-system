package main

import (
	"github.com/xuri/excelize/v2"
	"reflect"
	"testing"
	"time"
)

func TestOutcomeBeijingBoundary(t *testing.T) {
	unlock := time.Date(2026, 12, 29, 0, 0, 0, 0, cn)
	for _, tc := range []struct {
		status string
		date   any
		at     time.Time
		want   bool
	}{
		{"submitted", "2026-12-28", unlock.Add(-time.Nanosecond), false},
		{"submitted", "2026-12-28", unlock, true},
		{"submitted", "2026-12-28", unlock.UTC(), true},
		{"draft", "2026-12-28", unlock, false}, {"returned", "2026-12-28", unlock, false},
		{"submitted", "2026-02-30", unlock, false}, {"submitted", nil, unlock, false},
	} {
		allowed, _, _ := outcomeGate(tc.status, tc.date, tc.at)
		if allowed != tc.want {
			t.Fatalf("gate %v got %v", tc, allowed)
		}
	}
}

func TestOutcomePermissionsConditionsAndExport(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("outcome_alice", "reporter")
	b := admin.create("outcome_bob", "reporter")
	manager := admin.create("outcome_manager", "manager")
	p := sample()
	p["data"].(M)["x_date"] = time.Now().In(cn).AddDate(0, 0, -1).Format("2006-01-02")
	r := a.ask(200, "save", p)
	id := r["id"]
	a.ask(409, "outcome", M{"id": id, "version": 0, "result": "won", "winningPrice": 10})
	r = a.ask(200, "submit", r)
	var original string
	check(s.db.QueryRow("SELECT payload FROM reports WHERE id=?", id).Scan(&original))
	for _, actor := range []client{b, admin, manager} {
		actor.ask(403, "outcome", M{"id": id, "version": 0, "result": "won", "winningPrice": 10})
	}
	a.ask(400, "outcome", M{"id": id, "version": 0, "result": "invalid"})
	a.ask(400, "outcome", M{"id": id, "version": 0, "result": "won"})
	a.ask(400, "outcome", M{"id": id, "version": 0, "result": "won", "winningPrice": -1})
	a.ask(400, "outcome", M{"id": id, "version": 0, "result": "won", "winningPrice": 10, "lossReason": "报价偏离"})
	admin.ask(200, "deadline", M{"deadline": "2000-01-01T00:00:00Z"})
	saved := a.ask(200, "outcome", M{"id": id, "version": 0, "result": "won", "winningPrice": 10.25})
	if saved["version"] != 1.0 {
		t.Fatal(saved)
	}
	a.ask(409, "outcome", M{"id": id, "version": 0, "result": "won", "winningPrice": 12})
	a.ask(400, "outcome", M{"id": id, "version": 1, "result": "lost", "lossReason": "其它"})
	a.ask(400, "outcome", M{"id": id, "version": 1, "result": "lost", "lossReason": "报价偏离", "contractPrice": 2})
	a.ask(200, "outcome", M{"id": id, "version": 1, "result": "won", "winningPrice": 12, "contractPrice": 13})
	a.ask(200, "outcome", M{"id": id, "version": 2, "result": "lost", "lossReason": "技术标-未入围"})
	list := admin.ask(200, "reports", nil)["records"].([]any)
	o := list[0].(M)["outcome"].(M)
	if o["result"] != "lost" || o["winningPrice"] != nil || o["contractPrice"] != nil || o["updatedBy"] != "姓名outcome_alice" {
		t.Fatal(o)
	}
	if len(b.ask(200, "reports", nil)["records"].([]any)) != 0 {
		t.Fatal("cross-user read")
	}
	var after, status string
	check(s.db.QueryRow("SELECT payload,status FROM reports WHERE id=?", id).Scan(&after, &status))
	if after != original || status != "submitted" {
		t.Fatal("submitted base record modified")
	}
	book, e := excelize.OpenReader(admin.request("export", nil).Body)
	check(e)
	defer book.Close()
	rows, e := book.GetRows("填报总表")
	check(e)
	if !reflect.DeepEqual(rows[0][11:18], []string{"开标结果", "中标价（万元）", "合同价（万元）", "未中标原因", "延期开标时间", "结果补录人", "结果补录时间"}) || rows[1][11] != "未中标" || rows[1][12] != "/" || rows[1][13] != "/" || rows[1][14] != "技术标-未入围" {
		t.Fatal(rows)
	}
	admin.ask(200, "return", M{"id": id, "version": r["version"], "reason": "需修正"})
	a.ask(409, "outcome", M{"id": id, "version": 3, "result": "lost", "lossReason": "资信不满足"})
}

func TestOutcomeFutureMissingDateAndConcurrency(t *testing.T) {
	_, admin := setup(t)
	a := admin.create("race_outcome", "reporter")
	for _, date := range []string{"", time.Now().In(cn).AddDate(0, 0, 2).Format("2006-01-02")} {
		p := sample()
		p["data"].(M)["x_date"] = date
		r := a.ask(200, "save", p)
		r = a.ask(200, "submit", r)
		a.ask(409, "outcome", M{"id": r["id"], "version": 0, "result": "lost", "lossReason": "报价偏离"})
	}
	p := sample()
	p["data"].(M)["x_date"] = time.Now().In(cn).AddDate(0, 0, -1).Format("2006-01-02")
	r := a.ask(200, "save", p)
	r = a.ask(200, "submit", r)
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			statuses <- a.request("outcome", M{"id": r["id"], "version": 0, "result": "won", "winningPrice": 1}).Code
		}()
	}
	one, two := <-statuses, <-statuses
	if !((one == 200 && two == 409) || (two == 200 && one == 409)) {
		t.Fatal(one, two)
	}
}
