package cli

import (
	"github.com/spf13/cobra"
)

func Execute(version, commit, buildTime string) error {
	root := &cobra.Command{
		Use:     "bujigraph",
		Short:   "Knowledge graph builder for codebases and mixed media",
		Long:    "bujigraph turns any folder of code, docs, papers, images, or videos into a queryable knowledge graph. Go port of graphify.",
		Version: version + " (" + commit + " " + buildTime + ")",
	}

	root.AddCommand(
		newRunCmd(),
		newUpdateCmd(),
		newClusterOnlyCmd(),
		newCloneCmd(),
		newMergeCmd(),
		newInstallCmd(),
		newServeCmd(),
		newWatchCmd(),
		newWikiCmd(),
		newPathCmd(),
		newExplainCmd(),
		newFindCmd(),
		newMCPCmd(),
	)

	return root.Execute()
}
