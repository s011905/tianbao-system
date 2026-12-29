package main

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type report struct {
	Outcome     *outcome `json:"outcome"`
	ID          int64    `json:"id"`
	Version     int64    `json:"version"`
	FormVersion int      `json:"formVersion"`
	Owner       int64    `json:"owner"`
	Name        string   `json:"name"`
	Status      string   `json:"status"`
	Updated     string   `json:"updated"`
	Reason      string   `json:"reason"`
	Data        M        `json:"data"`
}

func (c *call) validate(fields []field, data, previous M) M {
	out := M{}
	seen := map[string]bool{}
	for _, f := range fields {
		k := f.Key
		seen[k] = true
		if f.Disabled || lateField(fields, f.Key) {
			if v, ok := previous[k]; ok {
				out[k] = v
			}
			continue
		}
		if f.Type == "serial" {
			continue
		}
		v := data[k]
		str, isString := v.(string)
		list, isList := v.([]any)
		if v == nil || (isString && strings.TrimSpace(str) == "") || (isList && len(list) == 0) {
			valid(!f.Required, f.Label+"为必填项")
			continue
		}
		msg := f.Label + "格式或取值无效"
		switch f.Type {
		case "location":
			valid(isString && validLocation(str), msg)
		case "text", "textarea":
			max := 500
			if f.Type == "textarea" {
				max = 10000
			}
			valid(isString && utf8.RuneCountInString(str) <= max, msg)
		case "number":
			num, ok := v.(float64)
			valid(ok && (f.Min == nil || num >= *f.Min) && (f.Max == nil || num <= *f.Max), msg)
		case "date":
			_, err := time.Parse("2006-01-02", str)
			valid(err == nil, msg)
		case "boolean":
			_, ok := v.(bool)
			valid(ok, msg)
		case "select":
			opts := f.Options
			if k == "category" {
				opts = []string{"a", "b", "c"}
			}
			valid(isString && slices.Contains(opts, str), msg)
		case "multiSelect":
			valid(isList && len(list) <= 100, msg)
			unique := []string{}
			for _, item := range list {
				s, ok := item.(string)
				valid(ok && slices.Contains(f.Options, s), msg)
				if !slices.Contains(unique, s) {
					unique = append(unique, s)
				}
			}
			v = unique
		case "attachment":
			id, ok := v.(float64)
			valid(ok && id > 0 && id == math.Trunc(id), msg)
			var n int
			check(c.QueryRow("SELECT count(*) FROM files WHERE id=? AND owner=?", id, c.ID).Scan(&n))
			require(n == 1)
		}
		out[k] = v
	}
	for k := range data {
		valid(seen[k], "存在未知字段，请刷新表单")
	}
	return out
}
func (c *call) change() any {
	var p struct {
		ID, Version int64
		FormVersion int
		Data        M
		Reason      string
	}
	c.input(&p)
	c.target = p.ID
	var r report
	if c.action == "return" {
		require(c.Role != "reporter")
	} else if c.action == "delete" {
		require(c.Role != "manager")
	} else {
		require(c.Role == "reporter")
	}
	if c.Role == "reporter" {
		c.open()
	}
	if p.ID != 0 {
		var raw string
		check(c.QueryRow("SELECT owner,version,form_version,status,payload FROM reports WHERE id=?", p.ID).Scan(&r.Owner, &r.Version, &r.FormVersion, &r.Status, &raw))
		require(c.Role != "reporter" || r.Owner == c.ID)
		current(r.Version == p.Version)
		check(json.Unmarshal([]byte(raw), &r.Data))
	} else {
		valid(c.action == "save" && p.Version == 0, "请先保存新记录")
	}
	at := now()
	if c.action == "return" {
		if r.Status != "submitted" {
			fail(409, "仅可退回已提交记录")
		}
		reason := strings.TrimSpace(p.Reason)
		valid(reason != "" && utf8.RuneCountInString(reason) <= 1000, "请填写退回原因，最多1000字")
		c.exec("UPDATE reports SET status='returned',reason=?,updated_at=?,updated_by=?,version=version+1 WHERE id=?", reason, at, c.ID, p.ID)
	} else {
		if r.Status == "submitted" {
			fail(409, "已提交记录须先退回")
		}
		switch c.action {
		case "delete":
			c.exec("DELETE FROM reports WHERE id=?", p.ID)
		case "save":
			v, fields := c.schema()
			current(p.FormVersion == v)
			valid(p.Data != nil, "缺少填报数据")
			payload := marshal(c.validate(fields, p.Data, r.Data))
			if p.ID == 0 {
				id, e := c.exec(`INSERT INTO reports(owner,form_version,status,payload,created_at,updated_at,updated_by)
      VALUES(?,?,'draft',?,?,?,?)`, c.ID, v, payload, at, at, c.ID).LastInsertId()
				check(e)
				c.target = id
			} else {
				c.exec("UPDATE reports SET payload=?,form_version=?,updated_at=?,updated_by=?,version=version+1 WHERE id=?", payload, v, at, c.ID, p.ID)
			}
		case "submit":
			v, f := c.schema()
			if r.FormVersion != v {
				fail(409, "请按最新表单编辑保存后再提交")
			}
			c.validate(f, r.Data, r.Data)
			c.exec("UPDATE reports SET status='submitted',submitted_at=?,updated_at=?,updated_by=?,version=version+1 WHERE id=?", at, at, c.ID, p.ID)
		}
	}
	return M{"id": c.target, "version": p.Version + 1}
}
func active(fields []field) []field {
	var out []field
	for _, f := range fields {
		if !f.Disabled && !f.Deleted {
			out = append(out, f)
		}
	}
	return out
}
func (c *call) reports(export bool) any {
	v, all := c.schema()
	fields := active(all)
	where := " FROM reports r JOIN users u ON u.id=r.owner WHERE 1=1"
	args := []any{}
	q := c.r.URL.Query()
	if c.Role == "reporter" {
		where += " AND r.owner=?"
		args = append(args, c.ID)
	}
	if status := q.Get("status"); status != "" {
		where += " AND r.status=?"
		args = append(args, status)
	}
	if name := q.Get("user"); name != "" {
		where += " AND (instr(u.nickname,?)>0 OR instr(u.username,?)>0)"
		args = append(args, name, name)
	}
	if project := q.Get("project"); project != "" {
		visible := slices.ContainsFunc(fields, func(f field) bool { return f.Key == "x_project" })
		valid(visible, "项目名称字段已停用")
		where += " AND instr(json_extract(r.payload,'$.x_project'),?)>0"
		args = append(args, project)
	}
	var count int
	check(c.QueryRow("SELECT count(*)"+where, args...).Scan(&count))
	page := min(c.page(), max(1, (count+19)/20))
	if export && count > 10000 {
		fail(409, "超过一万条，请按条件筛选后分批导出")
	}
	if export {
		where += " ORDER BY r.id ASC"
	} else {
		where += " ORDER BY r.id DESC LIMIT 20 OFFSET ?"
		args = append(args, (page-1)*20)
	}
	rows, e := c.Query(`SELECT r.id,r.version,r.owner,r.status,r.form_version,r.updated_at,r.reason,
 coalesce(nullif(u.nickname,''),u.username),r.payload`+where, args...)
	check(e)
	defer rows.Close()
	var book *sheet
	if export {
		book = newSheet(fields)
		defer book.close()
	}
	list := []report{}
	serial := 0
	for rows.Next() {
		var r report
		var raw string
		check(rows.Scan(&r.ID, &r.Version, &r.Owner, &r.Status, &r.FormVersion, &r.Updated, &r.Reason, &r.Name, &raw))
		var m M
		check(json.Unmarshal([]byte(raw), &m))
		r.Outcome = c.readOutcome(&r, m)
		mergeOutcome(all, m, r.Outcome)
		if r.Outcome.Updated != "" {
			if t, e := time.Parse(time.RFC3339Nano, r.Outcome.Updated); e == nil {
				if previous, e := time.Parse(time.RFC3339Nano, r.Updated); e == nil && t.After(previous) {
					r.Updated = r.Outcome.Updated
				}
			}
		}
		r.Data = M{}
		for _, f := range fields {
			if x, ok := m[f.Key]; ok {
				r.Data[f.Key] = x
			}
		}
		serial++
		if export {
			book.add(r, serial)
		} else {
			list = append(list, r)
		}
	}
	check(rows.Err())
	if export {
		c.target = int64(count)
		book.finish(c)
		return nil
	}
	return M{"records": list, "count": count, "page": page, "version": v, "fields": fields, "deadline": c.deadline()}
}
