package run

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"github.com/JetBrains/teamcity-cli/api"
	"github.com/JetBrains/teamcity-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

type runRestartOptions struct {
	watchFlags
	web bool
}

func newRunRestartCmd(f *cmdutil.Factory) *cobra.Command {
	opts := &runRestartOptions{}

	cmd := &cobra.Command{
		Use:   "restart <id>",
		Short: "Restart a run",
		Long: `Re-queue a run with the same job, branch, and revision.

The new run is a fresh build (new ID, new number) that reuses the
original's source revisions; parameters come from the job's current settings. Use --watch to stream the
restarted run until it completes.`,
		Args: cobra.ExactArgs(1),
		Example: `  teamcity run restart 12345
  teamcity run restart 12345 --watch`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRunRestart(f, args[0], opts)
		},
	}

	opts.addToCmd(cmd)
	cmd.Flags().BoolVarP(&opts.web, "web", "w", false, "Open in browser")

	return cmd
}

func runRunRestart(f *cmdutil.Factory, runID string, opts *runRestartOptions) error {
	p := f.Printer
	opts.resolve()

	client, err := f.Client()
	if err != nil {
		return err
	}

	originalBuild, err := client.GetBuild(f.Context(), runID)
	if err != nil {
		return fmt.Errorf("failed to get run: %w", err)
	}

	revisions, err := restartRevisions(f.Context(), client, originalBuild.ID)
	if err != nil {
		return fmt.Errorf("failed to get run revisions: %w", err)
	}

	newBuild, err := client.RunBuild(originalBuild.BuildTypeID, api.RunBuildOptions{
		Branch:         originalBuild.BranchName,
		ExactRevisions: revisions,
	})
	if err != nil {
		return fmt.Errorf("failed to trigger run: %w", err)
	}

	printQueuedRun(p, newBuild, fmt.Sprintf("%s (restart of %d)", originalBuild.BuildTypeID, originalBuild.ID))
	_, _ = fmt.Fprintf(p.Out, "  Job: %s\n", originalBuild.BuildTypeID)
	if originalBuild.BranchName != "" {
		_, _ = fmt.Fprintf(p.Out, "  Branch: %s\n", originalBuild.BranchName)
	}
	p.Info("  URL: %s", newBuild.WebURL)

	return afterQueue(f, newBuild, opts.web, &opts.watchFlags)
}

// restartRevisions fetches the run's pinned revisions, which GetBuild omits.
func restartRevisions(ctx context.Context, client api.ClientInterface, id int) ([]api.Revision, error) {
	path := fmt.Sprintf("/app/rest/builds/id:%d?fields=revisions(revision(version,vcsBranchName,vcs-root-instance(vcs-root-id)))", id)
	resp, err := client.RawRequest(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	var src struct {
		Revisions api.Revisions `json:"revisions"`
	}
	if err := json.Unmarshal(resp.Body, &src); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(src.Revisions.Revision, func(r api.Revision) bool { return r.VcsRootInstance == nil }), nil
}
