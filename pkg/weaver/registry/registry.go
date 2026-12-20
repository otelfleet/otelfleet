// Package registry embeds the collector and OpAMP supervisor internal metrics weaver registry.
package registry

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

const Builtin = "builtin:otelcol"

//go:embed otelcol/*.yaml
var files embed.FS

// Resolve replaces dir/otelcol with the embedded registry when registry is Builtin.
func Resolve(registry, dir string) (string, error) {
	if registry != Builtin {
		return registry, nil
	}
	out := filepath.Join(dir, "otelcol")
	if err := os.RemoveAll(out); err != nil {
		return "", err
	}
	sub, err := fs.Sub(files, "otelcol")
	if err != nil {
		return "", err
	}
	if err := os.CopyFS(out, sub); err != nil {
		return "", err
	}
	return filepath.Abs(out)
}
