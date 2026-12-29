package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql fields.json regions.json organizations.json loss_reasons.json bootstrap-fields.json web/dist
var assets embed.FS
var cn = time.FixedZone("CST", 8*3600)

type M = map[string]any
type user struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Role     string `json:"role"`
	Disabled bool   `json:"disabled"`
	Version  int64  `json:"version"`
}
type server struct {
	db          *sql.DB
	dir, origin string
	attempts    map[string][]time.Time
}
type call struct {
	*server
	*sql.Tx
	user
	r        *http.Request
	action   string
	target   int64
	token    string
	upload   *upload
	cleanup  func()
	download func(http.ResponseWriter)
}
type fault struct {
	status int
	msg    string
}

func fail(status int, msg string) { panic(fault{status, msg}) }
func check(err error) {
	if errors.Is(err, sql.ErrNoRows) {
		fail(404, "记录不存在")
	}
	if err != nil {
		panic(err)
	}
}
func require(ok bool) {
	if !ok {
		fail(403, "没有此操作权限")
	}
}
func valid(ok bool, msg string) {
	if !ok {
		fail(400, msg)
	}
}
func current(ok bool) {
	if !ok {
		fail(409, "记录或表单已变化，请刷新后重试")
	}
}
func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }
func random(n int) string {
	p := make([]byte, n)
	_, err := rand.Read(p)
	check(err)
	return hex.EncodeToString(p)
}
func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func passwordHash(pass, salt string) string {
	return salt + ":" + hex.EncodeToString(argon2.IDKey([]byte(pass), []byte(salt), 2, 32*1024, 1, 32))
}
func passwordOK(p string) bool {
	return utf8.RuneCountInString(p) >= 12 && utf8.RuneCountInString(p) <= 128 && regexp.MustCompile("[A-Za-z]").MatchString(p) && regexp.MustCompile("[0-9]").MatchString(p)
}
func marshal(v any) string { b, e := json.Marshal(v); check(e); return string(b) }
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func start(dir, origin, pass string) *server {
	if origin != "" {
		u, e := url.Parse(origin)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || "https://"+u.Host != origin {
			panic("PUBLIC_ORIGIN must be https://hostname without a path")
		}
	}
	check(os.MkdirAll(filepath.Join(dir, "uploads"), 0700))
	db, e := sql.Open("sqlite", filepath.Join(dir, "tianbao.db"))
	check(e)
	// A single connection serializes authorization, version checks and writes.
	db.SetMaxOpenConns(1)
	schema, e := assets.ReadFile("schema.sql")
	check(e)
	_, e = db.Exec(string(schema))
	check(e)
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	var n int
	check(tx.QueryRow("SELECT COUNT(*) FROM users").Scan(&n))
	if n == 0 {
		if !passwordOK(pass) {
			panic("首次启动需要设置 ADMIN_PASSWORD，12 至 128 位且包含字母和数字")
		}
		_, e = tx.Exec("INSERT INTO users(username,nickname,role,password) VALUES('admin','管理员','admin',?)", passwordHash(pass, random(16)))
		check(e)
		template := "fields.json"
		if os.Getenv("INITIAL_TEMPLATE") == "release" {
			template = "bootstrap-fields.json"
		}
		f, e := assets.ReadFile(template)
		check(e)
		_, e = tx.Exec("INSERT INTO forms VALUES(1,?,1,?)", string(f), now())
		check(e)
	}
	check(tx.Commit())
	upgradeWorkflow(db)
	upgradeOrganizations(db)
	mergeCityConstructionOptions(db)
	upgradeLossReasons(db)
	return &server{db: db, dir: dir, origin: origin, attempts: make(map[string][]time.Time)}
}
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if s.db.PingContext(r.Context()) != nil {
			http.Error(w, "unhealthy", 503)
			return
		}
		fmt.Fprint(w, "ok")
	})
	dist, e := fs.Sub(assets, "web/dist")
	check(e)
	index, e := fs.ReadFile(dist, "index.html")
	check(e)
	mux.Handle("GET /assets/", http.FileServerFS(dist))
	page := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(index)
	}
	mux.HandleFunc("GET /{$}", page)
	mux.HandleFunc("GET /api/tianbao-portal", page)
	for _, pattern := range []string{"POST /api/login", "POST /api/logout", "GET /api/session", "GET /api/users", "POST /api/user", "POST /api/publish", "GET /api/reports", "POST /api/save", "POST /api/submit", "POST /api/return", "POST /api/delete", "POST /api/upload", "GET /api/file", "GET /api/export", "POST /api/deadline", "GET /api/audit", "GET /api/orphans", "POST /api/cleanup", "POST /api/outcome"} {
		mux.HandleFunc(pattern, s.handle)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if origin := r.Header.Get("Origin"); origin != "" {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			local := (host == "localhost" || host == "127.0.0.1" || host == "::1") && origin == "http://"+r.Host
			if !local && (s.origin == "" || origin != s.origin || origin != "https://"+r.Host) {
				send(w, 403, M{"error": "请求来源不受信任，请检查 PUBLIC_ORIGIN 和反代 Host"})
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}
func (c *call) logAction(status int) {
	_, e := c.db.Exec("INSERT INTO audit(actor,action,target,result,at) VALUES(?,?,?,?,?)", c.ID, c.action, c.target, status, now())
	if e != nil {
		log.Print("audit write failed")
	}
}
func (s *server) handle(w http.ResponseWriter, r *http.Request) {
	c := &call{server: s, r: r, action: strings.TrimPrefix(r.URL.Path, "/api/")}
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(fault)
			if !ok {
				log.Printf("%s: internal error (%T)", c.action, v)
				f = fault{500, "服务处理失败，请检查存储和服务日志"}
			}
			if c.ID != 0 || c.action == "login" && f.status != 429 {
				c.logAction(f.status)
			}
			send(w, f.status, M{"error": f.msg})
		}
	}()
	if c.action == "upload" {
		var id int64
		e := s.db.QueryRow(authQuery, rToken(r), time.Now().Unix()).Scan(&id, &c.Username, &c.Nickname, &c.Role, &c.Disabled, &c.Version)
		if e != nil {
			fail(401, "请重新登录")
		}
		require(c.Role == "reporter")
		c.upload = receive(w, r, s.dir)
		defer func() {
			if c.upload.temp != "" {
				os.Remove(c.upload.temp)
			}
		}()
	} else if r.Method == "POST" {
		media, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
		if strings.TrimSpace(media) != "application/json" {
			fail(415, "请使用 JSON 请求")
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
		if e != nil {
			fail(413, "请求体过大")
		}
		r.Body = io.NopCloser(strings.NewReader(string(b)))
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	check(e)
	defer tx.Rollback()
	c.Tx = tx
	if c.action != "login" {
		c.token = rToken(r)
		e = tx.QueryRow(authQuery, c.token, time.Now().Unix()).Scan(&c.ID, &c.Username, &c.Nickname, &c.Role, &c.Disabled, &c.Version)
		if errors.Is(e, sql.ErrNoRows) {
			fail(401, "会话已失效，请重新登录")
		}
		check(e)
	}
	defer func() {
		if c.cleanup != nil {
			c.cleanup()
		}
	}()
	result := c.dispatch()
	if c.action != "session" && c.action != "reports" && c.action != "audit" {
		_, e = tx.Exec("INSERT INTO audit(actor,action,target,result,at) VALUES(?,?,?,?,?)", c.ID, c.action, c.target, 200, now())
		check(e)
	}
	check(tx.Commit())
	if c.upload != nil {
		c.upload.temp = ""
	}
	if c.download != nil {
		c.download(w)
		return
	}
	send(w, 200, result)
}

const authQuery = `SELECT u.id,username,nickname,role,disabled,version FROM sessions s JOIN users u ON s.user_id=u.id WHERE s.digest=? AND s.expires>? AND NOT u.disabled`

func rToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return ""
	}
	return digest(h[7:])
}
func (c *call) input(v any) {
	d := json.NewDecoder(c.r.Body)
	d.DisallowUnknownFields()
	valid(d.Decode(v) == nil && d.Decode(new(any)) == io.EOF, "请求格式错误")
}
func (c *call) exec(q string, args ...any) sql.Result {
	res, e := c.Exec(q, args...)
	check(e)
	return res
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "init-volume" {
		initializeVolume()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "health" {
		resp, e := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1:8080/healthz")
		if e != nil || resp.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	dir := os.Getenv("DATA_DIR")
	if dir == "" {
		dir = "data"
	}
	addr := os.Getenv("LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	s := start(dir, os.Getenv("PUBLIC_ORIGIN"), os.Getenv("ADMIN_PASSWORD"))
	defer s.db.Close()
	log.Print("填报服务已启动 ", addr)
	srv := &http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 120 * time.Second, WriteTimeout: 180 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	log.Fatal(srv.ListenAndServe())
}
