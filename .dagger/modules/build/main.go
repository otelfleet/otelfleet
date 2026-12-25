// Package build builds otelfleet's UI, server and plugins.
//
// Each binary gets the dependencies it requires. It heavily uses caching
// to speed up NPM & go builds.
package build

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"dagger.io/dagger/core"
)

const goModule = "github.com/otelfleet/otelfleet"

// Build builds otelfleet artifacts from the workspace.
type Build struct {
	// Go toolchain image.
	GoImage string
	// Node.js image for the UI build.
	NodeImage string
	// Alpine image used to unpack the weaver release.
	AlpineImage string
	// Version of open-telemetry/weaver embedded in plugin_weaver.
	WeaverVersion string

	// +private
	GoSource *core.Directory
	// +private
	UISource *core.Directory
	// +private
	TestenvSource *core.Directory
	// +private
	HostBinaries *core.Directory
}

func New(
	ws *core.Workspace,
	// +default="golang:1.27.4-alpine"
	goImage string,
	// +default="node:22-alpine"
	nodeImage string,
	// +default="alpine:3.21"
	alpineImage string,
	// +default="0.28.0"
	weaverVersion string,
) *Build {
	return &Build{
		GoImage:       goImage,
		NodeImage:     nodeImage,
		AlpineImage:   alpineImage,
		WeaverVersion: weaverVersion,
		// The root module ignores ui/; build outputs are .gitignored.
		GoSource: ws.Directory("/", core.WorkspaceDirectoryOpts{
			Gitignore: true,
			Exclude:   []string{".git", ".dagger", "ui", "examples", "package", "internal/testenv", "**/*.md"},
		}),
		UISource: ws.Directory("/ui", core.WorkspaceDirectoryOpts{
			Gitignore: true,
			Exclude:   []string{"node_modules", ".storybook", "**/*.stories.tsx"},
		}),
		TestenvSource: ws.Directory("/internal/testenv", core.WorkspaceDirectoryOpts{
			Gitignore: true,
			Exclude:   []string{"**/*_test.go", "**/*.md", "Makefile"},
		}),
		HostBinaries: ws.Directory("/", core.WorkspaceDirectoryOpts{
			Include: []string{"bin/**", "plugins/**"},
		}),
	}
}

// UI returns the built UI, the contents of pkg/services/ui/dist. It runs
// the two halves of `npm run build`, tsc -b and vite build, in parallel.
func (m *Build) UI(ctx context.Context) (*core.Directory, error) {
	src := m.npmInstall().WithDirectory(".", m.UISource)
	typecheck := src.WithExec([]string{"node", "node_modules/@typescript/native/bin/tsc", "-b"})
	dist := src.WithExec([]string{"npx", "vite", "build"}).Directory("/src/pkg/services/ui/dist")

	errs := make(chan error, 2)
	go func() { _, err := typecheck.Sync(ctx); errs <- err }()
	go func() { _, err := dist.Sync(ctx); errs <- err }()
	if err := errors.Join(<-errs, <-errs); err != nil {
		return nil, err
	}
	return dist.WithNewFile(".gitkeep", ""), nil
}

// NodeModules returns ui/node_modules for a goos/goarch host. Linux means glibc.
func (m *Build) NodeModules(
	// +default="linux"
	goos string,
	// +default="amd64"
	goarch string,
) *core.Directory {
	cpu := goarch
	if goarch == "amd64" {
		cpu = "x64"
	}
	flags := []string{"--os=" + goos, "--cpu=" + cpu}
	if goos == "linux" {
		flags = append(flags, "--libc=glibc")
	}
	return m.npmInstall(flags...).Directory("node_modules")
}

// npmInstall must not depend on UI sources, or every edit reinstalls.
func (m *Build) npmInstall(flags ...string) *core.Container {
	deps := m.UISource.Filter(core.DirectoryFilterOpts{Include: []string{"package.json", "package-lock.json"}})
	return core.NewContainer().
		From(m.NodeImage).
		WithMountedCache("/root/.npm", core.NewCacheVolume("otelfleet-npm")).
		WithWorkdir("/src/ui").
		WithDirectory(".", deps).
		WithExec(append([]string{"npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"}, flags...))
}

// Weaver returns the weaver binary for goos/goarch, verified against the
// release's sha256.
func (m *Build) Weaver(
	ctx context.Context,
	// +default="linux"
	goos string,
	// +default="amd64"
	goarch string,
) (*core.File, error) {
	target, err := weaverTarget(goos, goarch)
	if err != nil {
		return nil, err
	}
	asset := fmt.Sprintf("weaver-%s.tar.xz", target)
	url := fmt.Sprintf("https://github.com/open-telemetry/weaver/releases/download/v%s/%s", m.WeaverVersion, asset)
	sum, err := core.HTTP(url + ".sha256").Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch %s.sha256: %w", asset, err)
	}
	fields := strings.Fields(sum)
	if len(fields) == 0 {
		return nil, fmt.Errorf("%s.sha256: empty", asset)
	}
	archive := core.HTTP(url, core.HTTPOpts{Checksum: "sha256:" + fields[0]})
	return core.NewContainer().
		From(m.AlpineImage).
		WithExec([]string{"apk", "add", "--no-cache", "xz"}).
		WithMountedFile("/tmp/"+asset, archive).
		WithWorkdir("/out").
		WithExec([]string{"sh", "-euc", `
			xz -dc "/tmp/$1" | tar -x
			bin=$(find . -type f -name weaver | head -n1)
			[ -n "$bin" ] || { echo "no weaver binary in $1" >&2; exit 1; }
			install -m 0755 "$bin" /weaver
		`, "sh", asset}).
		File("/weaver"), nil
}

// Binaries builds the server, testenv and plugins into bin/ and plugins/
func (m *Build) Binaries(
	ctx context.Context,
	// Embedded as pkg/version.Version.
	// +default="dev"
	version string,
	// Embedded as pkg/version.Commit.
	// +optional
	commit string,
	// +default="linux"
	goos string,
	// +default="amd64"
	goarch string,
	// Subset of server, testenv, metrics, logs, traces, weaver. Default: all.
	// +optional
	targets []string,
) (*core.Directory, error) {
	if len(targets) == 0 {
		targets = []string{"server", "testenv", "metrics", "logs", "traces", "weaver"}
	}
	var ui *core.Directory
	ldflags := fmt.Sprintf("-X %[1]s/pkg/version.Version=%[2]s -X %[1]s/pkg/version.Commit=%[3]s", goModule, version, commit)
	out := core.NewDirectory()
	var err error
	for _, t := range targets {
		src := m.GoSource
		pkg := "."
		var dir, dest string
		switch t {
		case "server":
			dir, dest = ".", "bin/otelfleet"
			pkg = "./cmd/server"
			if ui, err = m.uiOnce(ctx, ui); err != nil {
				return nil, err
			}
			src = src.WithDirectory("pkg/services/ui/dist", ui)
		case "testenv":
			dir, dest = "internal/testenv", "bin/testenv"
			pkg = "./cmd"
			if ui, err = m.uiOnce(ctx, ui); err != nil {
				return nil, err
			}
			src = src.WithDirectory("pkg/services/ui/dist", ui).WithDirectory(dir, m.TestenvSource)
		case "weaver":
			weaver, err := m.Weaver(ctx, goos, goarch)
			if err != nil {
				return nil, err
			}
			dir, dest = "cmd/plugin/weaver", "plugins/plugin_weaver"
			src = src.WithFile("cmd/plugin/weaver/dist/weaver", weaver, core.DirectoryWithFileOpts{Permissions: 0o755})
		case "metrics", "logs", "traces":
			dir, dest = "cmd/plugin/"+t, "plugins/plugin_"+t
		default:
			return nil, fmt.Errorf("unknown target %q", t)
		}
		bin := m.goBase(src, goos, goarch, dir).
			WithDirectory("/src", src).
			WithExec([]string{"go", "build", "-trimpath", "-ldflags=" + ldflags, "-o", "/out/bin", pkg}).
			File("/out/bin")
		out = out.WithFile(dest, bin)
	}
	return out, nil
}

// BinariesChanges returns Binaries as changes to the workspace's copies, so
// applying it writes only the binaries that differ.
func (m *Build) BinariesChanges(
	ctx context.Context,
	// Embedded as pkg/version.Version.
	// +default="dev"
	version string,
	// Embedded as pkg/version.Commit.
	// +optional
	commit string,
	// +default="linux"
	goos string,
	// +default="amd64"
	goarch string,
	// Subset of server, testenv, metrics, logs, traces, weaver. Default: all.
	// +optional
	targets []string,
) (*core.Changeset, error) {
	out, err := m.Binaries(ctx, version, commit, goos, goarch, targets)
	if err != nil {
		return nil, err
	}
	paths, err := out.Glob(ctx, "*/*")
	if err != nil {
		return nil, err
	}
	host := m.HostBinaries.Filter(core.DirectoryFilterOpts{Include: paths})
	return out.Changes(host), nil
}

// uiOnce returns ui, building it if it is nil.
func (m *Build) uiOnce(ctx context.Context, ui *core.Directory) (*core.Directory, error) {
	if ui != nil {
		return ui, nil
	}
	return m.UI(ctx)
}

// goBase is a Go container in the module at dir of src with its dependencies
// downloaded. Its layers depend only on that go.mod and the root one.
func (m *Build) goBase(src *core.Directory, goos, goarch, dir string) *core.Container {
	mods := src.Filter(core.DirectoryFilterOpts{Include: []string{
		"go.mod", "go.sum", path.Join(dir, "go.mod"), path.Join(dir, "go.sum"),
	}})
	return core.NewContainer().
		From(m.GoImage).
		WithEnvVariable("CGO_ENABLED", "0").
		WithEnvVariable("GOOS", goos).
		WithEnvVariable("GOARCH", goarch).
		WithEnvVariable("GOTOOLCHAIN", "local").
		WithMountedCache("/go/pkg/mod", core.NewCacheVolume("otelfleet-gomod")).
		WithEnvVariable("GOCACHE", "/root/.cache/go-build").
		WithMountedCache("/root/.cache/go-build", core.NewCacheVolume("otelfleet-gobuild")).
		WithDirectory("/src", mods).
		WithWorkdir(path.Join("/src", dir)).
		WithExec([]string{"go", "mod", "download"})
}

func weaverTarget(goos, goarch string) (string, error) {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[goarch]
	osName := map[string]string{"linux": "unknown-linux-musl", "darwin": "apple-darwin"}[goos]
	if arch == "" || osName == "" {
		return "", fmt.Errorf("weaver: unsupported platform %s/%s", goos, goarch)
	}
	return arch + "-" + osName, nil
}
