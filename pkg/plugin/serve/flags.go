package serve

import (
	"flag"
	"fmt"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
)

// Flag sets a flag registered on flag.CommandLine from the StartRequest.
type Flag struct {
	Name  string
	Value func(*pluginv1alpha1.StartRequest) string
}

// ApplyFlags ignores os.Args.
func ApplyFlags(req *pluginv1alpha1.StartRequest, flags []Flag) error {
	if err := flag.CommandLine.Parse(nil); err != nil {
		return err
	}
	for _, f := range flags {
		if err := flag.Set(f.Name, f.Value(req)); err != nil {
			return fmt.Errorf("set -%s: %w", f.Name, err)
		}
	}
	return nil
}

func DataPath(req *pluginv1alpha1.StartRequest) string {
	return req.GetDataPath()
}

func Retention(req *pluginv1alpha1.StartRequest) string {
	return fmt.Sprintf("%dms", req.GetRetention().AsDuration().Milliseconds())
}

func Constant(v string) func(*pluginv1alpha1.StartRequest) string {
	return func(*pluginv1alpha1.StartRequest) string { return v }
}
