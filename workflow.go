package main

import (
	"database/sql"
	"encoding/json"
	"strings"
)

func resultKind(label string) string {
	switch strings.TrimSpace(label) {
	case "开标结果":
		return "result"
	case "中标价", "中标价（万元）":
		return "winning"
	case "合同价", "合同价（万元）":
		return "contract"
	case "未中标", "未中标原因":
		return "loss"
	case "延期开标时间", "延期开标日期", "预后/延期开标时间":
		return "postponed"
	}
	return ""
}
func lateField(fields []field, key string) bool {
	late := false
	for _, f := range fields {
		if f.Disabled || f.Deleted {
			continue
		}
		if f.Key == key {
			return late || resultKind(f.Label) != ""
		}
		if f.Key == "x_remark" || f.Label == "备注" {
			late = true
		}
	}
	return false
}
func mergeOutcome(fields []field, data M, o *outcome) {
	if o == nil {
		return
	}
	for k, v := range o.Data {
		data[k] = v
	}
	if o.Result == "" {
		return
	}
	for _, f := range fields {
		switch resultKind(f.Label) {
		case "result":
			data[f.Key] = outcomeName(o.Result)
		case "winning":
			data[f.Key] = nil
			if o.WinningPrice != nil {
				data[f.Key] = *o.WinningPrice
			}
		case "contract":
			data[f.Key] = nil
			if o.ContractPrice != nil {
				data[f.Key] = *o.ContractPrice
			}
		case "loss":
			data[f.Key] = o.LossReason
		case "postponed":
			data[f.Key] = o.PostponedDate
		}
	}
}

type regionLists struct {
	Provinces map[string]string `json:"province_list"`
	Cities    map[string]string `json:"city_list"`
	Counties  map[string]string `json:"county_list"`
}

var regions = func() regionLists {
	var r regionLists
	b, e := assets.ReadFile("regions.json")
	check(e)
	check(json.Unmarshal(b, &r))
	return r
}()

// Stored as names, independent of third-party codes; validate the complete hierarchy.
func validLocation(text string) bool {
	parts := strings.Split(text, " / ")
	if len(parts) != 3 {
		return false
	}
	for p, n := range regions.Provinces {
		if n != parts[0] {
			continue
		}
		for c, cn := range regions.Cities {
			if c[:2] != p[:2] || cn != parts[1] {
				continue
			}
			for a, an := range regions.Counties {
				if a[:4] == c[:4] && an == parts[2] {
					return true
				}
			}
		}
	}
	return false
}

func upgradeWorkflow(db *sql.DB) {
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	_, e = tx.Exec("CREATE TABLE IF NOT EXISTS app_migrations(name TEXT PRIMARY KEY)")
	check(e)
	var n int
	check(tx.QueryRow("SELECT count(*) FROM app_migrations WHERE name='opening-workflow-v2'").Scan(&n))
	if n > 0 {
		return
	}
	// Rebuild the small result table transactionally to extend its CHECK constraint.
	_, e = tx.Exec(`CREATE TABLE report_outcomes_v2(
 report_id INTEGER PRIMARY KEY REFERENCES reports(id) ON DELETE CASCADE,
 version INTEGER NOT NULL DEFAULT 1,result TEXT NOT NULL CHECK(result IN ('qualified','won','lost','postponed')),
 winning_price REAL,contract_price REAL,loss_reason TEXT NOT NULL DEFAULT '',
 updated_at TEXT NOT NULL,updated_by INTEGER NOT NULL REFERENCES users,
 postponed_date TEXT NOT NULL DEFAULT '',extra_data TEXT NOT NULL DEFAULT '{}');
 INSERT INTO report_outcomes_v2(report_id,version,result,winning_price,contract_price,loss_reason,updated_at,updated_by)
 SELECT report_id,version,result,winning_price,contract_price,loss_reason,updated_at,updated_by FROM report_outcomes;
 DROP TABLE report_outcomes;ALTER TABLE report_outcomes_v2 RENAME TO report_outcomes;`)
	check(e)
	var version int
	var raw string
	check(tx.QueryRow("SELECT version,fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&version, &raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	// Upgrade imported legacy result columns without touching historical form versions.
	legacy := false
	for _, f := range fields {
		if !f.Deleted && resultKind(f.Label) != "" {
			legacy = true
		}
	}
	if legacy {
		location, postponed := false, false
		for i := range fields {
			f := &fields[i]
			if f.Label == "项目地点" {
				location = true
				f.Type = "location"
			}
			switch resultKind(f.Label) {
			case "result":
				f.Type = "select"
				f.Options = []string{"预审合格", "中标", "未中标", "延期"}
			case "winning", "contract":
				f.Type = "number"
			case "loss":
				f.Label = "未中标原因"
				f.Type = "select"
				f.Options = append([]string{}, lossReasons...)
			case "postponed":
				f.Type = "date"
				f.Label = "延期开标时间"
				postponed = true
			}
		}
		if !location {
			idx := len(fields)
			for i, f := range fields {
				if f.Key == "x_remark" || f.Label == "备注" {
					idx = i
					break
				}
			}
			fields = append(fields, field{})
			copy(fields[idx+1:], fields[idx:])
			fields[idx] = field{Key: "x_location", Label: "项目地点", Type: "location"}
		}
		if !postponed {
			fields = append(fields, field{Key: "x_postponed_date", Label: "延期开标时间", Type: "date"})
		}
		var admin int
		check(tx.QueryRow("SELECT id FROM users WHERE role='admin' ORDER BY id LIMIT 1").Scan(&admin))
		_, e = tx.Exec("INSERT INTO forms VALUES(?,?,?,?)", version+1, marshal(fields), admin, now())
		check(e)
	}
	_, e = tx.Exec("INSERT INTO app_migrations VALUES('opening-workflow-v2')")
	check(e)
	check(tx.Commit())
}
