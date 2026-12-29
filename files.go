package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const fileLimit = 20 << 20

type upload struct {
	name, temp, mime, hash string
	size                   int64
}

func receive(w http.ResponseWriter, r *http.Request, dir string) *upload {
	r.Body = http.MaxBytesReader(w, r.Body, fileLimit+(1<<20))
	mr, e := r.MultipartReader()
	valid(e == nil, "请上传文件")
	part, e := mr.NextPart()
	valid(e == nil && part.FormName() == "file", "请选择文件")
	name := filepath.Base(strings.ReplaceAll(part.FileName(), "\\", "/"))
	valid(name != "." && name != "/" && name != "" && len(name) <= 255 && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0, "文件名无效")
	if allow := os.Getenv("ALLOWED_EXTENSIONS"); allow != "" {
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
		valid(ext != "" && strings.Contains(","+strings.ToLower(allow)+",", ","+ext+","), "不支持该文件类型")
	}
	f, e := os.CreateTemp(filepath.Join(dir, "uploads"), ".pending-")
	check(e)
	done := false
	defer func() {
		f.Close()
		if !done {
			os.Remove(f.Name())
		}
	}()
	hash := sha256.New()
	size, e := io.Copy(io.MultiWriter(f, hash), io.LimitReader(part, fileLimit+1))
	if size > fileLimit {
		fail(413, "单个附件不能超过20 MB")
	}
	valid(e == nil && size > 0, "附件为空或传输失败")
	_, e = mr.NextPart()
	valid(e == io.EOF, "每次仅可上传一个附件")
	check(f.Sync())
	check(f.Close())
	done = true
	return &upload{name, f.Name(), part.Header.Get("Content-Type"), hex.EncodeToString(hash.Sum(nil)), size}
}
func (c *call) store() any {
	c.open()
	u := c.upload
	key := random(24)
	id, e := c.exec("INSERT INTO files(owner,name,object_key,size,mime,sha256,created_at) VALUES(?,?,?,?,?,?,?)", c.ID, u.name, key, u.size, u.mime, u.hash, now()).LastInsertId()
	check(e)
	path := filepath.Join(c.dir, "uploads", key)
	check(os.Rename(u.temp, path))
	u.temp = path
	c.target = id
	return M{"id": id, "name": u.name}
}
func (c *call) file() any {
	id, e := strconv.ParseInt(c.r.URL.Query().Get("id"), 10, 64)
	valid(e == nil && id > 0, "附件编号无效")
	c.target = id
	var key, name string
	check(c.QueryRow("SELECT object_key,name FROM files WHERE id=? AND (owner=? OR ?!='reporter')", id, c.ID, c.Role).Scan(&key, &name))
	f, e := os.Open(filepath.Join(c.dir, "uploads", key))
	check(e)
	c.cleanup = func() { f.Close() }
	c.download = func(w http.ResponseWriter) {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
		http.ServeContent(w, c.r, "", time.Time{}, f)
	}
	return nil
}

// Count every retained field, including deleted and disabled attachments.
const unused = ` WHERE f.created_at < ? AND NOT EXISTS (
 SELECT 1 FROM reports r JOIN json_each(r.payload) p
 JOIN json_each((SELECT fields FROM forms ORDER BY version DESC LIMIT 1)) d
 WHERE json_extract(d.value,'$.type')='attachment' AND json_extract(d.value,'$.key')=p.key AND p.value=f.id)`

func (c *call) orphans() any {
	before := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339Nano)
	if c.action == "orphans" {
		rows, e := c.Query("SELECT f.id,f.name,f.size,f.created_at FROM files f"+unused+" ORDER BY id LIMIT 100", before)
		check(e)
		defer rows.Close()
		list := []M{}
		for rows.Next() {
			var id, size int64
			var name, at string
			check(rows.Scan(&id, &name, &size, &at))
			list = append(list, M{"id": id, "name": name, "size": size, "time": at})
		}
		check(rows.Err())
		return list
	}
	var p struct{ ID int64 }
	c.input(&p)
	c.target = p.ID
	var key string
	check(c.QueryRow("SELECT f.object_key FROM files f"+unused+" AND f.id=?", before, p.ID).Scan(&key))
	c.exec("DELETE FROM files WHERE id=?", p.ID)
	c.download = func(w http.ResponseWriter) {
		if e := os.Remove(filepath.Join(c.dir, "uploads", key)); e != nil && !os.IsNotExist(e) {
			send(w, 500, M{"error": "文件清理失败，请检查磁盘权限"})
			return
		}
		send(w, 200, M{"ok": true})
	}
	return nil
}

type sheet struct {
	file                   *excelize.File
	fields                 []field
	missing                []string
	spool                  *os.File
	header                 []any
	widths                 []float64
	headerStyle, bodyStyle int
}

func newSheet(fields []field) *sheet {
	f := excelize.NewFile()
	check(f.SetSheetName("Sheet1", "填报总表"))
	head := []any{}
	for _, d := range fields {
		head = append(head, d.Label)
	}
	missing := []string{}
	for _, label := range []string{"开标结果", "中标价（万元）", "合同价（万元）", "未中标原因", "延期开标时间"} {
		exists := false
		for _, f := range fields {
			if resultKind(f.Label) == resultKind(label) {
				exists = true
			}
		}
		if !exists {
			missing = append(missing, label)
			head = append(head, label)
		}
	}
	head = append(head, "结果补录人", "结果补录时间")
	head = append(head, "填报人", "最新填报时间", "表单版本")
	border := []excelize.Border{{Type: "left", Color: "809096", Style: 1}, {Type: "right", Color: "809096", Style: 1}, {Type: "top", Color: "809096", Style: 1}, {Type: "bottom", Color: "809096", Style: 1}}
	align := &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true}
	style, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF", Size: 11}, Fill: excelize.Fill{Type: "pattern", Color: []string{"154B50"}, Pattern: 1}, Alignment: align, Border: border})
	check(e)
	body, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Size: 11}, Alignment: align, Border: border})
	check(e)
	spool, e := os.CreateTemp("", "export-rows-*.jsonl")
	check(e)
	b := &sheet{file: f, fields: fields, missing: missing, spool: spool, header: head, widths: make([]float64, len(head)), headerStyle: style, bodyStyle: body}
	b.measure(head)
	return b
}
func (b *sheet) add(r report, n int) {
	row := []any{}
	for _, f := range b.fields {
		v := r.Data[f.Key]
		if f.Type == "serial" {
			v = n
		}
		if f.Key == "category" && v != nil {
			v = map[string]string{"a": "自投", "b": "其它1", "c": "其它2"}[v.(string)]
		}
		if items, ok := v.([]any); ok {
			var parts []string
			for _, item := range items {
				parts = append(parts, item.(string))
			}
			v = strings.Join(parts, "、")
		}
		row = append(row, v)
	}
	o := r.Outcome
	if o == nil {
		o = &outcome{}
	}
	for _, label := range b.missing {
		var value any
		switch resultKind(label) {
		case "result":
			value = outcomeName(o.Result)
		case "winning":
			if o.WinningPrice != nil {
				value = *o.WinningPrice
			}
		case "contract":
			if o.ContractPrice != nil {
				value = *o.ContractPrice
			}
		case "loss":
			value = o.LossReason
		case "postponed":
			value = o.PostponedDate
		}
		row = append(row, value)
	}
	updated := ""
	if o.Updated != "" {
		t, e := time.Parse(time.RFC3339Nano, o.Updated)
		check(e)
		updated = t.In(cn).Format("2006/01/02 15:04:05")
	}
	row = append(row, o.UpdatedBy, updated)
	t, e := time.Parse(time.RFC3339Nano, r.Updated)
	check(e)
	row = append(row, r.Name, t.In(cn).Format("2006/01/02 15:04:05"), r.FormVersion)
	for i, v := range row {
		if v == nil {
			row[i] = "/"
		} else if text, ok := v.(string); ok && strings.TrimSpace(text) == "" {
			row[i] = "/"
		}
	}
	b.measure(row)
	check(json.NewEncoder(b.spool).Encode(row))
}
func (b *sheet) finish(c *call) {
	sw, e := b.file.NewStreamWriter("填报总表")
	check(e)
	for i, w := range b.widths {
		check(sw.SetColWidth(i+1, i+1, w))
	}
	check(sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}))
	check(sw.SetRow("A1", styledRow(b.header, b.headerStyle), excelize.RowOpts{Height: b.rowHeight(b.header, 30)}))
	_, e = b.spool.Seek(0, 0)
	check(e)
	decoder := json.NewDecoder(b.spool)
	for n := 2; ; n++ {
		var row []any
		e = decoder.Decode(&row)
		if e == io.EOF {
			break
		}
		check(e)
		check(sw.SetRow("A"+strconv.Itoa(n), styledRow(row, b.bodyStyle), excelize.RowOpts{Height: b.rowHeight(row, 24)}))
	}
	check(sw.Flush())
	f, e := os.CreateTemp("", "export-*.xlsx")
	check(e)
	c.cleanup = func() { f.Close(); os.Remove(f.Name()) }
	check(b.file.Write(f))
	_, e = f.Seek(0, 0)
	check(e)
	c.download = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "填报总表.xlsx"}))
		_, _ = io.Copy(w, f)
	}
}

func (b *sheet) close() { b.file.Close(); b.spool.Close(); os.Remove(b.spool.Name()) }
func styledRow(row []any, style int) []any {
	cells := make([]any, len(row))
	for i, v := range row {
		cells[i] = excelize.Cell{StyleID: style, Value: v}
	}
	return cells
}
func textUnits(s string) float64 {
	var width float64
	for _, r := range s {
		switch {
		case r == '\r':
		case r == '\t':
			width += 4
		case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r):
		case unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hangul, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) || r >= 0xFF01 && r <= 0xFF60:
			width += 2
		default:
			width++
		}
	}
	return width
}
func (b *sheet) measure(row []any) {
	for i, v := range row {
		for _, line := range strings.Split(fmt.Sprint(v), "\n") {
			b.widths[i] = max(b.widths[i], min(60, max(10, textUnits(line)+2)))
		}
	}
}
func (b *sheet) rowHeight(row []any, minimum float64) float64 {
	height := minimum
	for i, v := range row {
		lines := 0.0
		for _, line := range strings.Split(fmt.Sprint(v), "\n") {
			lines += max(1, math.Ceil(textUnits(line)/max(1, b.widths[i]-2)))
		}
		height = max(height, lines*16+8)
	}
	return min(409.5, height)
}
