//go:build linux || darwin

// Command plugin_weaver execs the embedded weaver binary with its arguments.
package main

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

//go:embed all:dist
var dist embed.FS

func main() {
	bin, err := dist.ReadFile("dist/weaver")
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(os.Stderr, "plugin_weaver built without weaver; run make build-plugin-weaver")
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "plugin_weaver:", err)
		os.Exit(1)
	}
	target, err := extract(bin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "plugin_weaver:", err)
		os.Exit(1)
	}
	err = syscall.Exec(target, append([]string{"weaver"}, os.Args[1:]...), os.Environ()) //nolint:gosec // target is the embedded binary
	fmt.Fprintln(os.Stderr, "plugin_weaver:", err)
	os.Exit(1)
}

// extract writes bin under the user cache dir, keyed by its sha256, unless it is already there.
func extract(bin []byte) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(bin)
	dir := filepath.Join(cache, "otelfleet-weaver", hex.EncodeToString(sum[:]))
	target := filepath.Join(dir, "weaver")
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "weaver-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(bin); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Chmod(0o700); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return target, os.Rename(f.Name(), target)
}
