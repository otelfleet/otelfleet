//go:build linux || darwin

// Command plugin_weaver runs the embedded weaver binary as an otelfleet plugin.
package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/plugin/serve"
	"github.com/otelfleet/otelfleet/pkg/weaver"
	"github.com/otelfleet/otelfleet/pkg/weaver/registry"
)

//go:embed all:dist
var dist embed.FS

type weaverPlugin struct {
	logger *slog.Logger
	cli    *weaver.CLI
}

func (p *weaverPlugin) Start(req *pluginv1alpha1.StartRequest) (http.Handler, string, error) {
	bin, err := dist.ReadFile("dist/weaver")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", errors.New("plugin_weaver built without weaver; run make build-plugins")
	}
	if err != nil {
		return nil, "", err
	}
	// weaver runs with a different working directory
	dataPath, err := filepath.Abs(req.GetDataPath())
	if err != nil {
		return nil, "", err
	}
	target, err := extract(bin, filepath.Join(dataPath, ".cache"))
	if err != nil {
		return nil, "", err
	}
	reg, err := registry.Resolve(registry.Builtin, dataPath)
	if err != nil {
		return nil, "", err
	}
	ctx := context.Background()
	p.cli, err = weaver.NewCLI(ctx, weaver.CLIOptions{
		Binary:   target,
		Registry: reg,
		CacheDir: dataPath,
		Logger:   p.logger,
	})
	if err != nil {
		return nil, "", err
	}
	version, err := p.cli.Version(ctx)
	if err != nil {
		return nil, "", err
	}
	return weaver.NewHandler(p.cli.Check), version, nil
}

func (p *weaverPlugin) Stop() error {
	return p.cli.Close(context.Background())
}

// extract writes bin under cache, keyed by its sha256, unless it is already there.
func extract(bin []byte, cache string) (string, error) {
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

// newLogger writes the JSON lines the host decodes; the host applies its own level.
func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func main() {
	// go-plugin replaces os.Stderr inside Serve
	serve.Serve(&weaverPlugin{logger: newLogger(os.Stderr)})
}
