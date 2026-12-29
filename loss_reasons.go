package main

import (
	"database/sql"
	"encoding/json"
)

var lossReasons = func() []string {
	var out []string
	b, e := assets.ReadFile("loss_reasons.json")
	check(e)
	check(json.Unmarshal(b, &out))
	return out
}()

func upgradeLossReasons(db *sql.DB) {
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	var done int
	check(tx.QueryRow("SELECT count(*) FROM app_migrations WHERE name='loss-reasons-v3'").Scan(&done))
	if done > 0 {
		return
	}
	var version int
	var raw string
	check(tx.QueryRow("SELECT version,fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&version, &raw))
	var fields []field
	check(json.Unmarshal([]byte(raw), &fields))
	previous := marshal(fields)
	for i := range fields {
		f := &fields[i]
		if !f.Deleted && resultKind(f.Label) == "loss" {
			f.Type = "select"
			f.Options = append([]string{}, lossReasons...)
		}
	}
	if previous != marshal(fields) {
		var admin int
		check(tx.QueryRow("SELECT id FROM users WHERE role='admin' ORDER BY id LIMIT 1").Scan(&admin))
		_, e = tx.Exec("INSERT INTO forms VALUES(?,?,?,?)", version+1, marshal(fields), admin, now())
		check(e)
	}
	_, e = tx.Exec("INSERT INTO app_migrations VALUES('loss-reasons-v3')")
	check(e)
	check(tx.Commit())
}
