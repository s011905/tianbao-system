package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/xuri/excelize/v2"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

const testPassword = "QaOnly-123456"

type client struct {
	t     *testing.T
	h     http.Handler
	token string
}

func (a client) request(path string, body any) *httptest.ResponseRecorder {
	method := "GET"
	var reader io.Reader
	ct := "application/json"
	if body != nil {
		method = "POST"
		if b, ok := body.([]byte); ok {
			buf := &bytes.Buffer{}
			w := multipart.NewWriter(buf)
			f, _ := w.CreateFormFile("file", "报告.txt")
			f.Write(b)
			w.Close()
			ct = w.FormDataContentType()
			reader = buf
		} else {
			reader = strings.NewReader(marshal(body))
		}
	}
	r := httptest.NewRequest(method, "http://localhost/api/"+path, reader)
	r.Header.Set("Authorization", "Bearer "+a.token)
	r.Header.Set("Content-Type", ct)
	r.Header.Set("Origin", "http://localhost")
	w := httptest.NewRecorder()
	a.h.ServeHTTP(w, r)
	return w
}
func (a client) ask(status int, path string, p any) M {
	a.t.Helper()
	w := a.request(path, p)
	if w.Code != status {
		a.t.Fatalf("%s: want %d got %d: %.220s", path, status, w.Code, w.Body.String())
	}
	var out M
	if strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") && w.Body.Bytes()[0] == '{' {
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			a.t.Fatal(e)
		}
	}
	return out
}
func (a client) login(name string) client {
	a.token = a.ask(200, "login", M{"username": name, "password": testPassword})["token"].(string)
	return a
}
func (a client) create(name, role string) client {
	a.ask(200, "user", M{"username": name, "nickname": "姓名" + name, "role": role, "password": testPassword})
	return a.login(name)
}
func setup(t *testing.T) (*server, client) {
	s := start(t.TempDir(), "https://tb.example.org", testPassword)
	t.Cleanup(func() { s.db.Close() })
	return s, client{t, s.routes(), ""}.login("admin")
}
func sample() M {
	return M{"version": 0, "formVersion": 1, "data": M{"category": "a", "x_project": "=报价", "x_amount": 12.3, "x_date": "2026-10-12", "x_unit": "苏州二建", "x_profession": "港航", "x_remark": "备注"}}
}
func TestFlowAndExport(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("alice", "reporter")
	b := admin.create("bob", "reporter")
	manager := admin.create("manager", "manager")
	a.ask(403, "users", nil)
	a.ask(403, "publish", M{})
	a.ask(403, "export", nil)
	a.ask(403, "audit", nil)
	manager.ask(403, "user", M{})
	manager.ask(403, "save", sample())
	admin.ask(403, "save", sample())
	admin.ask(400, "user", M{"role": "admin", "username": "xxx"})
	admin.ask(403, "user", M{"id": 1, "nickname": "xxx", "role": "reporter"})
	a.ask(400, "upload", M{"name": "bad"})
	a.ask(400, "upload", []byte{})
	raw := []byte("中文附件")
	file := a.ask(200, "upload", raw)
	if file["id"] != 1.0 {
		t.Fatal(file)
	}
	b.ask(404, "file?id=1", nil)
	for _, u := range []client{a, admin, manager} {
		w := u.request("file?id=1", nil)
		if !bytes.Equal(w.Body.Bytes(), raw) {
			t.Fatal("attachment mismatch")
		}
	}
	p := sample()
	p["data"].(M)["privateAttachmentId"] = file["id"]
	b.ask(403, "save", p)
	r := a.ask(200, "save", p)
	if b.ask(200, "reports", nil)["count"] != 0.0 || manager.ask(200, "reports?status=draft&project=报价&user=alice", nil)["count"] != 1.0 {
		t.Fatal("rows scope/filter")
	}
	b.ask(403, "submit", r)
	b.ask(403, "delete", r)
	manager.ask(403, "delete", r)
	a.ask(409, "submit", M{"id": 1, "version": 0})
	r = a.ask(200, "submit", r)
	admin.ask(409, "delete", r)
	a.ask(409, "submit", r)
	manager.ask(400, "return", r)
	r["reason"] = "补充"
	r = manager.ask(200, "return", r)
	manager.ask(200, "deadline", M{"deadline": "2020-01-01T00:00:00Z"})
	a.ask(409, "delete", r)
	a.ask(409, "submit", r)
	a.ask(409, "save", sample())
	a.ask(409, "upload", raw)
	manager.ask(200, "deadline", M{"deadline": ""})
	w := manager.request("export", nil)
	book, e := excelize.OpenReader(w.Body)
	if e != nil {
		t.Fatal(e)
	}
	defer book.Close()
	rows, e := book.GetRows("填报总表")
	expected := []string{"性质", "附件", "序号", "所属单元", "项目名称", "专业类型", "招标金额（万元）", "开标/预审时间", "项目地点", "隶属总部", "备注", "开标结果", "中标价（万元）", "合同价（万元）", "未中标原因", "延期开标时间", "结果补录人", "结果补录时间", "填报人", "最新填报时间", "表单版本"}
	if e != nil || len(rows) != 2 || !reflect.DeepEqual(rows[0], expected) || !reflect.DeepEqual(rows[1][:11], []string{"自投", "1", "1", "苏州二建", "=报价", "港航", "12.3", "2026-10-12", "/", "/", "备注"}) {
		t.Fatal(rows, e)
	}
	if value, e := book.GetCellFormula("填报总表", "E2"); value != "" || e != nil {
		t.Fatal("unexpected formula")
	}
	if _, e = time.Parse("2006/01/02 15:04:05", rows[1][19]); e != nil {
		t.Fatal(e)
	}
	_, e = s.db.Exec("UPDATE files SET created_at='2020-01-01'")
	if e != nil {
		t.Fatal(e)
	}
	admin.ask(404, "cleanup", M{"id": 1})
	admin.ask(200, "delete", r)
	a.ask(404, "delete", r)
	admin.ask(200, "cleanup", M{"id": 1})
	admin.ask(404, "file?id=1", nil)
	if logs := admin.request("audit", nil); strings.Contains(logs.Body.String(), testPassword) || !strings.Contains(logs.Body.String(), "submit") {
		t.Fatal("audit")
	}
}
func TestPublishAndValidation(t *testing.T) {
	_, admin := setup(t)
	a := admin.create("testa", "reporter")
	for key, value := range (M{"x_profession": "铁路", "x_amount": -1, "x_date": "2026-02-30", "category": "自投", "x_project": "", "unknown": 123}) {
		p := sample()
		p["data"].(M)[key] = value
		a.ask(400, "save", p)
	}
	p := sample()
	r := a.ask(200, "save", p)
	fields := admin.ask(200, "session", nil)["fields"].([]any)
	fields[10].(M)["deleted"] = true
	fields = append(fields, M{"label": "协议", "type": "boolean", "required": true}, M{"label": "地区", "type": "multiSelect", "options": []string{"北", "南"}})
	publish := M{"version": 1, "fields": fields}
	admin.ask(200, "publish", publish)
	admin.ask(409, "publish", publish)
	a.ask(409, "submit", r)
	a.ask(409, "save", p)
	p["id"] = r["id"]
	p["version"] = r["version"]
	p["formVersion"] = 2
	a.ask(400, "save", p)
	fields = admin.ask(200, "session", nil)["fields"].([]any)
	data := p["data"].(M)
	data[fields[11].(M)["key"].(string)] = false
	k := fields[12].(M)["key"].(string)
	data[k] = []string{"西"}
	a.ask(400, "save", p)
	data[k] = []string{"北", "南"}
	r = a.ask(200, "save", p)
	a.ask(200, "submit", r)
	if strings.Contains(a.request("reports", nil).Body.String(), "备注") {
		t.Fatal("hidden field leaked")
	}
	fields[4].(M)["type"] = "number"
	admin.ask(400, "publish", M{"fields": fields, "version": 2})
}
func TestConcurrencyAndRevoke(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("reporter", "reporter")
	r := a.ask(200, "save", sample())
	results := make(chan int, 10)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- a.request("submit", r).Code }()
	}
	wg.Wait()
	close(results)
	n := 0
	for code := range results {
		if code == 200 {
			n++
		} else if code != 409 {
			t.Fatal(code)
		}
	}
	if n != 1 {
		t.Fatal(n)
	}
	for i := 0; i < 21; i++ {
		a.ask(200, "save", sample())
	}
	if res := a.ask(200, "reports?page=2", nil); len(res["records"].([]any)) != 2 {
		t.Fatal(res["count"])
	}
	u := M{"id": 2, "nickname": "新用户", "role": "manager", "version": 1}
	admin.ask(200, "user", u)
	a.ask(401, "session", nil)
	a = a.login("reporter")
	u["version"] = 2
	u["password"] = "Password-123456"
	admin.ask(200, "user", u)
	a.ask(401, "session", nil)
	a.ask(401, "login", M{"username": "reporter", "password": testPassword})
	u["version"] = 3
	u["disabled"] = true
	admin.ask(200, "user", u)
	a.ask(401, "login", M{"username": "reporter", "password": "Password-123456"})
	a.ask(401, "reports", nil)
	admin.ask(200, "logout", M{})
	admin.ask(401, "session", nil)
	for _, origin := range []string{"https://untrusted.test", "http://tb.example.org", "https://tb.example.org"} {
		req := httptest.NewRequest("GET", "https://tb.example.org/healthz", nil)
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		s.routes().ServeHTTP(w, req)
		if (w.Code == 200) != (origin == s.origin) {
			t.Fatal(origin, w.Code)
		}
	}
}
func TestRestartAndRestore(t *testing.T) {
	s, admin := setup(t)
	a := admin.create("reporter", "reporter")
	a.ask(200, "upload", []byte("restore"))
	p := sample()
	p["data"].(M)["privateAttachmentId"] = 1
	a.ask(200, "save", p)
	s.db.Close()
	dir := filepath.Join(t.TempDir(), "data")
	if e := os.CopyFS(dir, os.DirFS(s.dir)); e != nil {
		t.Fatal(e)
	}
	restored := start(dir, "", "")
	defer restored.db.Close()
	u := client{t, restored.routes(), ""}.login("reporter")
	if u.ask(200, "reports", nil)["count"] != 1.0 || u.request("file?id=1", nil).Body.String() != "restore" {
		t.Fatal("restore failed")
	}
	for i := 0; i < 6; i++ {
		u.ask(401, "login", M{"username": "admin", "password": fmt.Sprint(i)})
	}
	u.ask(429, "login", M{"username": "admin", "password": testPassword})
}
