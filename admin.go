package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func (c *call) dispatch() any {
	switch c.action {
	case "login":
		return c.login()
	case "logout":
		c.exec("DELETE FROM sessions WHERE digest=?", c.token)
	case "session":
		version, fields := c.schema()
		if c.Role != "admin" {
			fields = active(fields)
		}
		return M{"user": c.user, "version": version, "fields": fields, "deadline": c.deadline()}
	case "outcome":
		return c.saveOutcome()
	case "reports":
		return c.reports(false)
	case "save", "submit", "return", "delete":
		return c.change()
	case "upload":
		return c.store()
	case "file":
		return c.file()
	case "export":
		require(c.Role != "reporter")
		return c.reports(true)
	case "deadline":
		require(c.Role != "reporter")
		var in struct{ Deadline string }
		c.input(&in)
		if in.Deadline != "" {
			t, e := time.Parse(time.RFC3339, in.Deadline)
			valid(e == nil, "截止时间无效")
			in.Deadline = t.UTC().Format(time.RFC3339)
		}
		c.exec("UPDATE settings SET deadline=?", in.Deadline)
	case "audit":
		require(c.Role != "reporter")
		rows, e := c.Query("SELECT at,coalesce(username,'—'),action,target,result FROM audit LEFT JOIN users ON users.id=audit.actor ORDER BY audit.id DESC LIMIT 200")
		check(e)
		defer rows.Close()
		out := []M{}
		for rows.Next() {
			var at, name, a string
			var target, status int
			check(rows.Scan(&at, &name, &a, &target, &status))
			out = append(out, M{"time": at, "user": name, "action": a, "target": target, "result": status})
		}
		check(rows.Err())
		return out
	case "publish":
		require(c.Role == "admin")
		return c.publish()
	case "users":
		require(c.Role == "admin")
		return c.users()
	case "user":
		require(c.Role == "admin")
		return c.editUser()
	case "orphans", "cleanup":
		require(c.Role == "admin")
		return c.orphans()
	default:
		fail(404, "接口不存在")
	}
	return M{"ok": true}
}
func (c *call) deadline() string {
	var d string
	check(c.QueryRow("SELECT deadline FROM settings").Scan(&d))
	return d
}
func (c *call) open() {
	if d := c.deadline(); d != "" {
		t, e := time.Parse(time.RFC3339, d)
		check(e)
		if !time.Now().Before(t) {
			fail(409, "填报已截止，请联系管理员")
		}
	}
}
func (c *call) login() any {
	var in struct{ Username, Password string }
	c.input(&in)
	name := strings.TrimSpace(in.Username)
	valid(len(name) <= 50 && len(in.Password) <= 512, "账号或密码格式错误")
	host, _, _ := net.SplitHostPort(c.r.RemoteAddr)
	// The upstream proxy can share one address across many users.
	key := strings.ToLower(name)
	t := time.Now()
	for k, list := range c.attempts {
		for len(list) > 0 && t.Sub(list[0]) > time.Minute {
			list = list[1:]
		}
		if len(list) == 0 {
			delete(c.attempts, k)
		} else {
			c.attempts[k] = list
		}
	}
	ip := "ip:" + host
	if len(c.attempts[key]) >= 6 || len(c.attempts[ip]) >= 40 {
		fail(429, "尝试过于频繁，请稍后重试")
	}
	var hash string
	err := c.QueryRow("SELECT id,password,disabled FROM users WHERE username=?", name).Scan(&c.ID, &hash, &c.Disabled)
	if err != nil && err != sql.ErrNoRows {
		check(err)
	}
	salt, _, _ := strings.Cut(hash, ":")
	got := passwordHash(in.Password, salt)
	if subtle.ConstantTimeCompare([]byte(got), []byte(hash)) != 1 || c.Disabled || err != nil {
		c.attempts[key] = append(c.attempts[key], t)
		c.attempts[ip] = append(c.attempts[ip], t)
		fail(401, "账号或密码错误，或账号已停用")
	}
	delete(c.attempts, key)
	tok := random(32)
	c.exec("DELETE FROM sessions WHERE expires<=?", t.Unix())
	c.exec("INSERT INTO sessions VALUES(?,?,?)", digest(tok), c.ID, t.Add(12*time.Hour).Unix())
	return M{"token": tok}
}
func (c *call) page() int {
	n, _ := strconv.Atoi(c.r.URL.Query().Get("page"))
	if n < 1 || n > 1000000 {
		return 1
	}
	return n
}
func (c *call) users() M {
	var count int
	check(c.QueryRow("SELECT count(*) FROM users").Scan(&count))
	rows, e := c.Query("SELECT id,username,nickname,role,disabled,version FROM users ORDER BY id LIMIT 50 OFFSET ?", (c.page()-1)*50)
	check(e)
	defer rows.Close()
	list := []user{}
	for rows.Next() {
		var u user
		check(rows.Scan(&u.ID, &u.Username, &u.Nickname, &u.Role, &u.Disabled, &u.Version))
		list = append(list, u)
	}
	check(rows.Err())
	return M{"users": list, "count": count}
}
func (c *call) editUser() any {
	var v struct {
		user
		Password string
	}
	c.input(&v)
	c.target = v.ID
	valid(v.Role == "reporter" || v.Role == "manager", "角色只能是填报人或汇总员")
	v.Nickname = strings.TrimSpace(v.Nickname)
	if v.Nickname == "" {
		v.Nickname = v.Username
	}
	valid(utf8.RuneCountInString(v.Nickname) <= 100 && v.Nickname != "", "请填写姓名，最多100字")
	var hash string
	if v.Password != "" || v.ID == 0 {
		valid(passwordOK(v.Password), "密码须12至128位，包含字母和数字")
		hash = passwordHash(v.Password, random(16))
	}
	if v.ID == 0 {
		valid(regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{2,49}$`).MatchString(v.Username), "账号须3至50位，字母开头，允许英文、数字及 _ . -")
		var n int
		check(c.QueryRow("SELECT count(*) FROM users WHERE username=?", v.Username).Scan(&n))
		valid(n == 0, "账号已存在")
		id, e := c.exec("INSERT INTO users(username,nickname,password,role,disabled) VALUES(?,?,?,?,?)", v.Username, v.Nickname, hash, v.Role, v.Disabled).LastInsertId()
		check(e)
		c.target = id
	} else {
		var oldRole string
		var version int64
		check(c.QueryRow("SELECT role,version FROM users WHERE id=?", v.ID).Scan(&oldRole, &version))
		require(oldRole != "admin" && c.ID != v.ID)
		current(version == v.Version)
		c.exec("UPDATE users SET nickname=?,role=?,disabled=?,password=coalesce(nullif(?,''),password),version=version+1 WHERE id=?", v.Nickname, v.Role, v.Disabled, hash, v.ID)
		if v.Role != oldRole || v.Disabled || hash != "" {
			c.exec("DELETE FROM sessions WHERE user_id=?", v.ID)
		}
	}
	return M{"id": c.target}
}

type field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Options  []string `json:"options,omitempty"`
	Required bool     `json:"required,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
	Deleted  bool     `json:"deleted,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
}

func (c *call) schema() (int, []field) {
	var version int
	var raw string
	check(c.QueryRow("SELECT version,fields FROM forms ORDER BY version DESC LIMIT 1").Scan(&version, &raw))
	var f []field
	check(json.Unmarshal([]byte(raw), &f))
	return version, f
}
func (c *call) publish() any {
	var in struct {
		Version int
		Fields  []field
	}
	c.input(&in)
	version, old := c.schema()
	current(in.Version == version)
	valid(len(in.Fields) > 0 && len(in.Fields) <= 60, "字段数量须为1到60，含历史字段")
	prev := map[string]field{}
	for _, f := range old {
		prev[f.Key] = f
	}
	keys, labels := map[string]bool{}, map[string]bool{}
	active := 0
	for i := range in.Fields {
		f := &in.Fields[i]
		f.Label = strings.TrimSpace(f.Label)
		if f.Key == "" {
			f.Key = "x_" + random(8)
		} else {
			before, ok := prev[f.Key]
			valid(ok && before.Type == f.Type && !keys[f.Key], "不能改变已发布字段类型或重复使用字段标识")
			valid(!before.Deleted || f.Deleted, "不能恢复已删除字段")
		}
		keys[f.Key] = true
		valid(f.Label != "" && utf8.RuneCountInString(f.Label) <= 50, "字段名称必填，最多50字")
		if f.Deleted {
			f.Disabled = true
		}
		if !f.Disabled {
			valid(!labels[f.Label], "启用中的字段名称不能重复")
			labels[f.Label] = true
			active++
		}
		switch f.Type {
		case "number":
			valid(f.Min == nil || f.Max == nil || *f.Min <= *f.Max, "数字下限不能大于上限")
		case "select", "multiSelect":
			if f.Key == "category" {
				f.Options = []string{"自投", "其它1", "其它2"}
			}
			seen := map[string]bool{}
			opts := []string{}
			for _, o := range f.Options {
				o = strings.TrimSpace(o)
				if o == "" || seen[o] {
					continue
				}
				valid(utf8.RuneCountInString(o) <= 100, "选项最多100字")
				seen[o] = true
				opts = append(opts, o)
			}
			valid(len(opts) > 0 && len(opts) <= 100, "单选或多选字段须提供1至100个选项")
			f.Options = opts
		case "serial":
			f.Required = false
		case "text", "textarea", "date", "boolean", "attachment", "location":
		default:
			fail(400, "字段类型无效")
		}
	}
	for k := range prev {
		valid(keys[k], "历史字段必须保留其定义")
	}
	valid(active > 0, "至少保留一个启用字段")
	c.target = int64(version + 1)
	c.exec("INSERT INTO forms VALUES(?,?,?,?)", c.target, marshal(in.Fields), c.ID, now())
	return M{"version": c.target}
}
