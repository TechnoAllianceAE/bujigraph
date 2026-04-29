package main

import (
	"fmt"
	"os"

	"github.com/TechnoAllianceAE/bujigraph/internal/cli"
)

var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

func main() {
	if err := cli.Execute(Version, Commit, BuildTime); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
