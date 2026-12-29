package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func initializeVolume() {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "数据目录初始化必须以容器内root运行")
		os.Exit(1)
	}
	dir := "/data"
	for _, p := range []string{dir, filepath.Join(dir, "uploads")} {
		if e := os.MkdirAll(p, 0700); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		if e := os.Chmod(p, 0700); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		if e := os.Chown(p, 10001, 10001); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
	}
}
