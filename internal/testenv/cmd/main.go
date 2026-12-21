package main

import (
	"os"

	"github.com/otelfleet/otelfleet/internal/testenv"
)

func main() {
	if err := testenv.BuildEnvCLI().Execute(); err != nil {
		os.Exit(1)
	}
}
