package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"
)

type outcome struct {
	Version       int64    `json:"version"`
	Result        string   `json:"result"`
	WinningPrice  *float64 `json:"winningPrice"`
	ContractPrice *float64 `json:"contractPrice"`
	LossReason    string   `json:"lossReason"`
	Updated       string   `json:"updated"`
	UpdatedBy     string   `json:"updatedBy"`
	UnlocksAt     string   `json:"unlocksAt"`
	CanEdit       bool     `json:"canEdit"`
	Hint          string   `json:"hint"`
	PostponedDate string   `json:"postponedDate"`
	Data          M        `json:"data"`
}

// Eligibility is computed from the submitted record, in Beijing time, on the server.
func outcomeGate(status string, date any, at time.Time) (bool, string, string) {
	if status != "submitted" {
		return false, "", "项目须先提交，退回期间不可补录"
	}
	text, ok := date.(string)
	if !ok {
		return false, "", "未填写有效开标日期，须先退回补齐"
	}
	opening, err := time.ParseInLocation("2006-01-02", text, cn)
	if err != nil {
		return false, "", "未填写有效开标日期，须先退回补齐"
	}
	unlock := opening.AddDate(0, 0, 1)
	if at.Before(unlock) {
		return false, unlock.Format(time.RFC3339), "开标日期次日北京时间00:00开放"
	}
	return true, unlock.Format(time.RFC3339), "仅项目填报人可补录，原项目内容保持锁定"
}

func (c *call) readOutcome(r *report, payload M) *outcome {
	o := &outcome{}
	var win, contract sql.NullFloat64
	var extra string
	err := c.QueryRow(`SELECT o.version,o.result,o.winning_price,o.contract_price,o.loss_reason,o.updated_at,
 coalesce(nullif(u.nickname,''),u.username),o.postponed_date,o.extra_data FROM report_outcomes o JOIN users u ON u.id=o.updated_by WHERE o.report_id=?`, r.ID).Scan(&o.Version, &o.Result, &win, &contract, &o.LossReason, &o.Updated, &o.UpdatedBy, &o.PostponedDate, &extra)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		check(err)
	}
	if win.Valid {
		o.WinningPrice = &win.Float64
	}
	if contract.Valid {
		o.ContractPrice = &contract.Float64
	}
	o.Data = M{}
	if extra != "" {
		check(json.Unmarshal([]byte(extra), &o.Data))
	}
	date := payload["x_date"]
	if o.Result == "postponed" {
		date = o.PostponedDate
	}
	allowed, unlock, hint := outcomeGate(r.Status, date, time.Now())
	o.UnlocksAt = unlock
	o.Hint = hint
	o.CanEdit = allowed && c.Role == "reporter" && r.Owner == c.ID
	return o
}

func (c *call) saveOutcome() any {
	require(c.Role == "reporter")
	var p struct {
		ID, Version                 int64
		Result                      string
		WinningPrice, ContractPrice *float64
		LossReason, PostponedDate   string
		Data                        M
	}
	c.input(&p)
	c.target = p.ID
	var owner int64
	var status, raw string
	check(c.QueryRow("SELECT owner,status,payload FROM reports WHERE id=?", p.ID).Scan(&owner, &status, &raw))
	require(owner == c.ID)
	var payload M
	check(json.Unmarshal([]byte(raw), &payload))
	previous := c.readOutcome(&report{ID: p.ID, Owner: owner, Status: status}, payload)
	date := payload["x_date"]
	if previous.Result == "postponed" {
		date = previous.PostponedDate
	}
	allowed, _, hint := outcomeGate(status, date, time.Now())
	if !allowed {
		fail(409, hint)
	}
	var old int64
	err := c.QueryRow("SELECT version FROM report_outcomes WHERE report_id=?", p.ID).Scan(&old)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		check(err)
	}
	current(p.Version == old)
	valid(slices.Contains([]string{"qualified", "won", "lost", "postponed"}, p.Result), "请选择有效开标结果")
	money := func(v *float64) bool {
		return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) && *v >= 0 && *v <= 1e12
	}
	if p.Result == "won" {
		valid(money(p.WinningPrice), "请填写有效中标价（万元）")
		valid(p.ContractPrice == nil || money(p.ContractPrice), "合同价须为有效非负金额（万元）")
		valid(p.LossReason == "", "中标项目不能填写未中标原因")
	} else if p.Result == "lost" {
		valid(p.WinningPrice == nil && p.ContractPrice == nil, "未中标项目不能填写中标价或合同价")
		valid(slices.Contains(lossReasons, p.LossReason), "请选择有效未中标原因")
	} else {
		valid(p.WinningPrice == nil && p.ContractPrice == nil && p.LossReason == "", "此结果不适用中标价、合同价或未中标原因")
	}
	if p.Result == "postponed" {
		t, e := time.ParseInLocation("2006-01-02", p.PostponedDate, cn)
		valid(e == nil && t.Format("2006-01-02") >= time.Now().In(cn).Format("2006-01-02"), "请选择今天或之后的延期开标日期")
	} else {
		valid(p.PostponedDate == "", "仅延期项目可填写延期开标时间")
	}
	_, all := c.schema()
	extraFields := []field{}
	for _, f := range all {
		if !f.Disabled && !f.Deleted && lateField(all, f.Key) && resultKind(f.Label) == "" {
			extraFields = append(extraFields, f)
		}
	}
	input := p.Data
	if input == nil {
		input = M{}
	}
	validated := c.validate(extraFields, input, previous.Data)
	extra := M{}
	for k, v := range previous.Data {
		extra[k] = v
	}
	for _, f := range extraFields {
		delete(extra, f.Key)
	}
	for k, v := range validated {
		extra[k] = v
	}
	c.exec(`INSERT INTO report_outcomes(report_id,version,result,winning_price,contract_price,loss_reason,updated_at,updated_by,postponed_date,extra_data)
 VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(report_id) DO UPDATE SET version=excluded.version,result=excluded.result,
 winning_price=excluded.winning_price,contract_price=excluded.contract_price,loss_reason=excluded.loss_reason,
 updated_at=excluded.updated_at,updated_by=excluded.updated_by,postponed_date=excluded.postponed_date,extra_data=excluded.extra_data`, p.ID, old+1, p.Result, p.WinningPrice, p.ContractPrice, p.LossReason, now(), c.ID, p.PostponedDate, marshal(extra))
	return M{"id": p.ID, "version": old + 1}
}

func outcomeName(value string) string {
	return map[string]string{"qualified": "预审合格", "won": "中标", "lost": "未中标", "postponed": "延期"}[value]
}
