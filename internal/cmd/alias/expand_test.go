package alias

import (
	"bytes"
	"errors"
	"runtime"
	"strings"
	"testing"

	"github.com/JetBrains/teamcity-cli/internal/cmdutil"
	"github.com/JetBrains/teamcity-cli/internal/output"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShellAliasUsesRawStreams(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	var rawOut, rawErr, wrapped bytes.Buffer
	f := &cmdutil.Factory{
		IOStreams: &cmdutil.IOStreams{In: strings.NewReader(""), Out: &rawOut, ErrOut: &rawErr},
		Printer:   &output.Printer{Out: &wrapped, ErrOut: &wrapped},
	}
	cmd := newShellAliasCmd(f, "greet", "echo hi; echo err >&2")
	require.NoError(t, cmd.RunE(cmd, nil))
	assert.Equal(t, "hi\n", rawOut.String())
	assert.Equal(t, "err\n", rawErr.String())
	assert.Empty(t, wrapped.String(), "subprocess output must go to the raw streams, not the spinner-wrapping Printer")
}

func TestExpandPositionalArgs(t *testing.T) {
	tests := []struct {
		name      string
		expansion string
		args      []string
		want      []string
	}{
		{"no placeholders no args", "run list --status=failure", nil, []string{"run", "list", "--status=failure"}},
		{"no placeholders with extra args", "run list --status=failure", []string{"--limit=5"}, []string{"run", "list", "--status=failure", "--limit=5"}},
		{"positional substitution", "run list --user=$1 --status=success", []string{"@me"}, []string{"run", "list", "--user=@me", "--status=success"}},
		{"multiple positional args", "run start --branch=$1 $2", []string{"main", "MyJob"}, []string{"run", "start", "--branch=main", "MyJob"}},
		{"positional plus extra args", "run list --user=$1", []string{"@me", "--limit=5"}, []string{"run", "list", "--user=@me", "--limit=5"}},
		{"unused positional placeholder", "run list --user=$1 --branch=$2", []string{"@me"}, []string{"run", "list", "--user=@me", "--branch=$2"}},
		{"double-digit placeholder not clobbered by single-digit", "$1 $10", []string{"A", "B", "C", "D", "E", "F", "G", "H", "I", "J"}, []string{"A", "J", "B", "C", "D", "E", "F", "G", "H", "I"}},
		{"arg with spaces stays one token", "run view $1", []string{"my build"}, []string{"run", "view", "my build"}},
		{"arg with spaces embedded in flag", "run list --user=$1", []string{"a b"}, []string{"run", "list", "--user=a b"}},
		{"arg with single quote does not break parsing", "run view $1", []string{"O'Brien"}, []string{"run", "view", "O'Brien"}},
		{"quoted placeholder keeps arg as one token", `run view "$1"`, []string{"my build"}, []string{"run", "view", "my build"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := expandArgs(tt.expansion, tt.args)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestAwesomeAliasesExpand(t *testing.T) {
	tests := []struct {
		name      string
		expansion string
		args      []string
		want      []string
	}{
		{"rl", "run list", nil, []string{"run", "list"}},
		{"rv", "run view $1", []string{"672699"}, []string{"run", "view", "672699"}},
		{"rw", "run view $1 --web", []string{"672699"}, []string{"run", "view", "672699", "--web"}},
		{"mine", "run list --user=@me", nil, []string{"run", "list", "--user=@me"}},
		{"fails", "run list --status=failure --since=24h", nil, []string{"run", "list", "--status=failure", "--since=24h"}},
		{"running", "run list --status=running", nil, []string{"run", "list", "--status=running"}},
		{"morning", "run list --status=failure --since=12h", nil, []string{"run", "list", "--status=failure", "--since=12h"}},
		{"go", "run start $1 --watch", []string{"MyJob"}, []string{"run", "start", "MyJob", "--watch"}},
		{"try", "run start $1 --local-changes --watch", []string{"MyJob"}, []string{"run", "start", "MyJob", "--local-changes", "--watch"}},
		{"hotfix", "run start $1 --top --clean --watch", []string{"MyJob"}, []string{"run", "start", "MyJob", "--top", "--clean", "--watch"}},
		{"retry", "run restart $1 --watch", []string{"672653"}, []string{"run", "restart", "672653", "--watch"}},
		{"rush", "queue top $1", []string{"672699"}, []string{"queue", "top", "672699"}},
		{"ok", "queue approve $1", []string{"672699"}, []string{"queue", "approve", "672699"}},
		{"maint", "agent disable $1", []string{"107004"}, []string{"agent", "disable", "107004"}},
		{"unmaint", "agent enable $1", []string{"107004"}, []string{"agent", "enable", "107004"}},
		{"whoami", "api /app/rest/users/current", nil, []string{"api", "/app/rest/users/current"}},
		{"rl+extra", "run list", []string{"--limit", "5"}, []string{"run", "list", "--limit", "5"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := expandArgs(tt.expansion, tt.args)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestIsHelpArg(t *testing.T) {
	assert.True(t, hasHelpFlag([]string{"--help"}))
	assert.True(t, hasHelpFlag([]string{"-h"}))
	assert.True(t, hasHelpFlag([]string{"foo", "--help"}))
	assert.False(t, hasHelpFlag([]string{"foo", "bar"}))
	assert.False(t, hasHelpFlag(nil))
}

// A user argument containing "$1" is not re-substituted by a later placeholder.
func TestExpandArgsDoesNotRescanArgValues(t *testing.T) {
	got, err := expandArgs("run start $2 --branch $1", []string{"main", "Cfg_$1"})
	require.NoError(t, err)
	assert.Equal(t, []string{"run", "start", "Cfg_$1", "--branch", "main"}, got)
}

// "$10" with fewer than 10 args stays literal instead of reading as "$1" + "0".
func TestExpandArgsMultiDigitPlaceholderOutOfRange(t *testing.T) {
	got, err := expandArgs("run view $10", []string{"a"})
	require.NoError(t, err)
	assert.NotContains(t, got, "a0")
}

// Shell alias: an argument containing "$1" is not re-substituted inside its own quoting.
func TestShellAliasDoesNotRescanArgValues(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	var out, errOut bytes.Buffer
	f := &cmdutil.Factory{
		IOStreams: &cmdutil.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: &errOut},
		Printer:   &output.Printer{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
	}
	cmd := newShellAliasCmd(f, "show", `printf '%s|' "$1" "$2"`)
	err := cmd.RunE(cmd, []string{"a b", "$1"})
	assert.NoError(t, err, "stderr=%q", errOut.String())
	assert.Equal(t, "a b|$1|", out.String())
}

// Shell alias exit status reaches main as *cmdutil.ExitError.
func TestShellAliasPropagatesExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	f := &cmdutil.Factory{
		IOStreams: &cmdutil.IOStreams{In: strings.NewReader(""), Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
		Printer:   &output.Printer{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
	}
	cmd := newShellAliasCmd(f, "fail", "exit 3")
	err := cmd.RunE(cmd, nil)
	ee, ok := errors.AsType[*cmdutil.ExitError](err)
	require.True(t, ok, "got %T: %v", err, err)
	assert.Equal(t, 3, ee.Code)
}

// Arguments with spaces and shell specials reach the command unchanged.
func TestShellAliasPreservesSpecialChars(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	var out bytes.Buffer
	f := &cmdutil.Factory{
		IOStreams: &cmdutil.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: &bytes.Buffer{}},
		Printer:   &output.Printer{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
	}
	cmd := newShellAliasCmd(f, "show", `printf '%s|' "$1" "$2" "$3"`)
	require.NoError(t, cmd.RunE(cmd, []string{"it's ok", "a !", "50% *off* (#1)"}))
	assert.Equal(t, "it's ok|a !|50% *off* (#1)|", out.String())
}

// Placeholders already quoted in the alias, like the documented notify-send example, keep the argument verbatim.
func TestShellAliasQuotedPlaceholder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires sh")
	}
	var out bytes.Buffer
	f := &cmdutil.Factory{
		IOStreams: &cmdutil.IOStreams{In: strings.NewReader(""), Out: &out, ErrOut: &bytes.Buffer{}},
		Printer:   &output.Printer{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}},
	}
	cmd := newShellAliasCmd(f, "notify", `printf '%s' "Build $1 done"`)
	require.NoError(t, cmd.RunE(cmd, []string{"main"}))
	assert.Equal(t, "Build main done", out.String())
}
