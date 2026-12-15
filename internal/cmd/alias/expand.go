package alias

import (
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"

	"github.com/JetBrains/teamcity-cli/internal/cmdutil"
	"github.com/JetBrains/teamcity-cli/internal/config"
	"github.com/JetBrains/teamcity-cli/internal/output"
	"github.com/buildkite/shellwords"
	"github.com/spf13/cobra"
)

const maxAliasDepth = 10

var aliasDepth int

func RegisterAliases(rootCmd *cobra.Command, f *cmdutil.Factory) {
	for name, expansion := range config.GetAllAliases() {
		if isBuiltinCommand(rootCmd, name) {
			f.Printer.Debug("skipping alias %q: conflicts with built-in command", name)
			continue
		}
		if exp, shell := config.ParseExpansion(expansion); shell {
			rootCmd.AddCommand(newShellAliasCmd(f, name, exp))
		} else {
			rootCmd.AddCommand(newExpansionAliasCmd(f.Printer, name, exp))
		}
	}
}

func isBuiltinCommand(rootCmd *cobra.Command, name string) bool {
	for _, c := range rootCmd.Commands() {
		if c.Annotations["is_alias"] == "true" {
			continue
		}
		if c.Name() == name || c.HasAlias(name) {
			return true
		}
	}
	return false
}

func newExpansionAliasCmd(p *output.Printer, name, expansion string) *cobra.Command {
	return &cobra.Command{
		Use:   name,
		Short: fmt.Sprintf("Alias for %q", expansion),
		Annotations: map[string]string{
			"is_alias":        "true",
			"alias_expansion": expansion,
		},
		DisableFlagParsing: true,
		SilenceUsage:       true,
		SilenceErrors:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if hasHelpFlag(args) {
				_, _ = fmt.Fprintf(p.Out, "Alias for %q\n", expansion)
				return nil
			}

			if aliasDepth >= maxAliasDepth {
				return errors.New("alias expansion depth limit exceeded (possible infinite loop)")
			}
			aliasDepth++
			defer func() { aliasDepth-- }()

			expanded, err := expandArgs(expansion, args)
			if err != nil {
				return err
			}
			root := cmd.Root()
			root.SetArgs(expanded)
			return root.Execute()
		},
	}
}

func newShellAliasCmd(f *cmdutil.Factory, name, expansion string) *cobra.Command {
	return &cobra.Command{
		Use:                name,
		Short:              fmt.Sprintf("Shell alias for %q", expansion),
		Annotations:        map[string]string{"is_alias": "true"},
		DisableFlagParsing: true,
		SilenceUsage:       true,
		SilenceErrors:      true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if hasHelpFlag(args) {
				_, _ = fmt.Fprintf(f.Printer.Out, "Shell alias for %q\n", expansion)
				return nil
			}
			output.StopSpinner() // the subprocess writes to the raw fds, never through the spinner-clearing stopWriter
			// Args go in as positional parameters ($0 is the alias name), so sh expands $1 with its own quoting rules.
			//nolint:gosec // shell aliases are user-defined, intentional shell execution
			c := exec.Command("sh", append([]string{"-c", expansion, name}, args...)...)
			// IOStreams, not Printer: Printer wraps stdout/stderr in a non-*os.File writer, which makes os/exec substitute pipes and the subprocess lose the TTY (no color/width, risk of Wait hanging on inherited pipe fds).
			c.Stdin = f.IOStreams.In
			c.Stdout = f.IOStreams.Out
			c.Stderr = f.IOStreams.ErrOut
			err := c.Run()
			if ee, ok := errors.AsType[*exec.ExitError](err); ok {
				return &cmdutil.ExitError{Code: max(ee.ExitCode(), 1)} // -1 when killed by a signal
			}
			return err
		},
	}
}

var placeholderRE = regexp.MustCompile(`\$[1-9][0-9]*`)

// substitute replaces in-range $N placeholders in one left-to-right pass, so substituted text is never rescanned.
func substitute(s string, args []string, used []bool) string {
	return placeholderRE.ReplaceAllStringFunc(s, func(m string) string {
		k, err := strconv.Atoi(m[1:])
		if err != nil || k > len(args) {
			return m
		}
		used[k-1] = true
		return args[k-1]
	})
}

func expandArgs(expansion string, args []string) ([]string, error) {
	tokens, err := shellwords.Split(expansion)
	if err != nil {
		return nil, fmt.Errorf("failed to parse alias expansion: %w", err)
	}
	used := make([]bool, len(args))
	for i, tok := range tokens {
		tokens[i] = substitute(tok, args, used)
	}
	for j, u := range used {
		if !u {
			tokens = append(tokens, args[j])
		}
	}
	return tokens, nil
}

func hasHelpFlag(args []string) bool {
	return slices.Contains(args, "--help") || slices.Contains(args, "-h")
}
