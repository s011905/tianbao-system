//go:build ignore

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type module struct{ Path, Version, Dir string }

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func copyFile(src, dest string) {
	b, e := os.ReadFile(src)
	must(e)
	must(os.MkdirAll(filepath.Dir(dest), 0755))
	must(os.WriteFile(dest, b, 0644))
}
func main() {
	root := os.Args[1]
	out, e := exec.Command("go", "list", "-m", "-json", "all").Output()
	must(e)
	decoder := json.NewDecoder(bytes.NewReader(out))
	var modules []map[string]string
	for {
		var m module
		e = decoder.Decode(&m)
		if e == io.EOF {
			break
		}
		must(e)
		if m.Version == "" {
			continue
		}
		modules = append(modules, map[string]string{"module": m.Path, "version": m.Version})
		entries, e := os.ReadDir(m.Dir)
		must(e)
		n := 0
		for _, f := range entries {
			upper := strings.ToUpper(f.Name())
			if !f.IsDir() && (strings.HasPrefix(upper, "LICENSE") || strings.HasPrefix(upper, "COPYING") || strings.HasPrefix(upper, "NOTICE") || upper == "AUTHORS") {
				copyFile(filepath.Join(m.Dir, f.Name()), filepath.Join(root, "go", m.Path+"@"+m.Version, f.Name()))
				n++
			}
		}
		if n == 0 {
			panic(fmt.Sprint("Missing license: ", m.Path))
		}
	}
	copyFile(filepath.Join(runtime.GOROOT(), "LICENSE"), filepath.Join(root, "go", "golang-LICENSE"))
	b, e := json.MarshalIndent(modules, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(root, "modules.json"), b, 0644))
}
