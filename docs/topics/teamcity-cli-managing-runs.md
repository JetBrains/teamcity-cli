[//]: # (title: Managing Runs)

<show-structure for="chapter" depth="2"/>

Runs represent build executions in TeamCity. The `teamcity run` command group lets you start builds, monitor them in real time, view logs and test results, manage artifacts, and organize runs with tags, comments, and pins.

> In TeamCity CLI, "run" is equivalent to "build" in the TeamCity web interface. See the [Glossary](teamcity-cli-glossary.md) for the full terminology mapping.

## Listing runs

View recent builds with `teamcity run list`:

```Shell
teamcity run list
```

<img src="run-list.gif" alt="Listing and filtering runs" border-effect="rounded"/>

### Favorite runs

Use `teamcity run list --favorites` to show the current user's favorite builds, including manually starred builds and builds TeamCity marked as important for you:

```Shell
teamcity run list --favorites
teamcity run list --favorites --status failure --limit 10
```

`--favorites` works with the existing `run list` filters and output modes.

### Filtering

Use flags to narrow results:

```Shell
# Builds for a specific job
teamcity run list --job MyProject_Build

# Filter by project
teamcity run list --project MyProject

# Filter by branch
teamcity run list --branch main

# Auto-detect the current git branch
teamcity run list --branch @this

# Filter by status
teamcity run list --status failure

# Show only your favorite builds
teamcity run list --favorites

# Show only your own recent builds
teamcity run list --user @me

# Show only the latest matching run
teamcity run list --user @me --branch @this --limit 1

# Filter by user who triggered the build
teamcity run list --user alice
teamcity run list --user @me

# Combine filters
teamcity run list --job MyProject_Build --status failure --branch main

# Filter by tag (repeat --tag to require all of them)
teamcity run list --tag release
teamcity run list --tag release --tag v1.0
```

> The `@me` shortcut substitutes the currently authenticated username.

### Filtering by revision

Use `--revision` to find all builds that include a specific VCS commit:

```Shell
# All builds for a commit
teamcity run list --revision abc1234

# Scoped to a specific job
teamcity run list --revision abc1234 --job MyProject_Build

# Auto-detect the current HEAD commit
teamcity run list --revision @head
```

> The `@head` shortcut resolves to the current `HEAD` commit SHA via `git rev-parse`.

### Time-based filtering

Use `--since` and `--until` to filter by time. Accepts duration offsets
(`24h`, `7d`, `2w`, `1mo`, `4w2d5h`) or ISO dates (`2026-01-15`,
`2026-01-15T12:00:00Z`):

```Shell
# Builds from the last 24 hours
teamcity run list --since 24h

# Builds from the last week
teamcity run list --since 7d

# Builds from a specific date onward
teamcity run list --since 2026-01-15

# Builds in a time range
teamcity run list --since 2026-01-15 --until 2026-01-20
```

### Limiting results

```Shell
teamcity run list --limit 20
teamcity run list --limit 0
```

Use `--limit 0` to remove the result limit. When a finite `--limit` hides
additional results, the CLI prints a hint on stderr (stdout and `--json` stay
unchanged).

Without a job filter, searches start with a window of 5,000 recent builds.
`--limit 0` does not remove this search limit. If runs are missing, narrow the
search with `--project` or `--job`, or increase the search window:

```Shell
TEAMCITY_LOOKUP_LIMIT=100000 teamcity run list --user @me
```

`TEAMCITY_LOOKUP_LIMIT` accepts a positive integer; zero and invalid values use
5,000.

### Output options

```Shell
# JSON output (see Scripting and automation for details)
teamcity run list --json
teamcity run list --json=id,status,webUrl

# Plain text for scripting
teamcity run list --plain
teamcity run list --plain --no-header
```

### run list flags

<table>
<tr>
<td>

Flag

</td>
<td>

Description

</td>
</tr>
<tr>
<td>

`-j`, `--job`

</td>
<td>

Filter by job (build configuration) ID

</td>
</tr>
<tr>
<td>

`-p`, `--project`

</td>
<td>

Filter by project ID

</td>
</tr>
<tr>
<td>

`-b`, `--branch`

</td>
<td>

Filter by branch name. Use `@this` to resolve the current git branch.

</td>
</tr>
<tr>
<td>

`--status`

</td>
<td>

Filter by status: `success`, `failure`, `running`, `queued`, `error`, or `unknown`

</td>
</tr>
<tr>
<td>

`--favorites`

</td>
<td>

Show favorite builds for the current user.

</td>
</tr>
<tr>
<td>

`-u`, `--user`

</td>
<td>

Filter by the user who triggered the build. Use `@me` for the current user.

</td>
</tr>
<tr>
<td>

`--revision`

</td>
<td>

Filter by VCS revision (commit SHA). Use `@head` to resolve the current git HEAD.

</td>
</tr>
<tr>
<td>

`-t`, `--tag`

</td>
<td>

Filter by tag (can be repeated, matches runs with all given tags)

</td>
</tr>
<tr>
<td>

`--since`

</td>
<td>

Show builds started after this time, excluding queued runs (for example, `24h`, `7d`, `2026-01-21`)

</td>
</tr>
<tr>
<td>

`--until`

</td>
<td>

Show builds started before this time

</td>
</tr>
<tr>
<td>

`-n`, `--limit`

</td>
<td>

Maximum number of runs to display (use 0 for all)

</td>
</tr>
<tr>
<td>

`--json`

</td>
<td>

Output as JSON. Use `--json=` to list available fields, `--json=f1,f2` for specific fields.

</td>
</tr>
<tr>
<td>

`--plain`

</td>
<td>

Tab-separated output for scripting

</td>
</tr>
<tr>
<td>

`--no-header`

</td>
<td>

Omit header row (use with `--plain`)

</td>
</tr>
<tr>
<td>

`-w`, `--web`

</td>
<td>

Open the list in the browser

</td>
</tr>
</table>

## Starting a run

Trigger a new build with `teamcity run start`:

```Shell
teamcity run start MyProject_Build
```

### Specifying a branch and revision

```Shell
# Build a specific branch
teamcity run start MyProject_Build --branch feature/login

# Build the branch you are currently on
teamcity run start MyProject_Build --branch @this

# Pin to a specific Git commit
teamcity run start MyProject_Build --branch main --revision abc123def

# Pin to the current HEAD
teamcity run start MyProject_Build --branch @this --revision @head
```

Without `--branch`, a pinned commit is checked out from each VCS root's default branch.

For jobs with multiple VCS roots, repeat `--revision ROOT=SHA[@BRANCH]` to pin
individual roots. Unspecified roots use TeamCity's normal revision selection.
`ROOT=@BRANCH` uses the latest revision TeamCity has already fetched for that root;
it does not fetch new commits. Use full refs for tags or pull requests.

```Shell
teamcity run start MyProject_Build --branch feature/game \
  --revision GameRepo=abc123@feature/game --revision AssetsRepo=@main
teamcity run start MyProject_Build --revision AssetsRepo=@refs/tags/v1.0
```

Root IDs are the VCS root IDs shown by `teamcity project vcs list`, not numeric
VCS root instance IDs. A root can appear only once, and bare and per-root forms
cannot be mixed. Bare `SHA`/`@head` still applies to every root and resolves locally;
per-root SHAs are passed verbatim. `--branch` is the build's logical branch;
use `@BRANCH` to specify a pinned root's own branch independently.
`--dry-run` displays the requested pins without resolving branch heads.

### Build parameters

Pass custom parameters, system properties, and environment variables:

```Shell
teamcity run start MyProject_Build \
  -P version=1.0 \
  -S build.number=123 \
  -E CI=true
```

### Build options

```Shell
# Clean all source files before building
teamcity run start MyProject_Build --clean

# Rebuild all dependencies
teamcity run start MyProject_Build --rebuild-deps

# Rebuild only failed dependencies
teamcity run start MyProject_Build --rebuild-failed-deps

# Reuse existing builds as snapshot dependencies (pin by build ID)
teamcity run start MyProject_Build --reuse-deps 6946,6917

# Add to the top of the queue
teamcity run start MyProject_Build --top

# Run on a specific agent
teamcity run start MyProject_Build --agent 5
```

### Versioned settings source

When a build configuration uses versioned settings, `--settings` chooses where the run's settings come from. Without the flag, the job's configured mode applies.

```Shell
# Load settings from the VCS revision
teamcity run start MyProject_Build --settings vcs

# Use the settings currently on the server
teamcity run start MyProject_Build --settings current
```

### Tags and comments

```Shell
teamcity run start MyProject_Build --tag release --tag v2.0 --comment "Release build"
```

### Start and watch

Add `--watch` to follow the build after starting it:

```Shell
teamcity run start MyProject_Build --branch main --watch
```

<img src="run-start-watch.gif" alt="Starting a build with --watch" border-effect="rounded"/>

You can also set a timeout or adjust the polling interval:

```Shell
teamcity run start MyProject_Build --watch --timeout 30m
teamcity run start MyProject_Build --watch --interval 10
```

### Personal builds

Include uncommitted local changes in a personal build:

```Shell
# Auto-detect changes from Git working directory
teamcity run start MyProject_Build --local-changes

# From a patch file
teamcity run start MyProject_Build --local-changes changes.patch

# From stdin
git diff | teamcity run start MyProject_Build --local-changes -
```

By default, the CLI pushes your branch to the remote before starting a personal build. Use `--no-push` to skip this:

```Shell
teamcity run start MyProject_Build --local-changes --no-push
```

### Dry run

Preview what would be triggered without actually starting a build:

```Shell
teamcity run start MyProject_Build --dry-run
```

### run start flags

<table>
<tr>
<td>

Flag

</td>
<td>

Description

</td>
</tr>
<tr>
<td>

`-b`, `--branch`

</td>
<td>

Branch to build. Use `@this` to resolve the current git branch.

</td>
</tr>
<tr>
<td>

`--revision`

</td>
<td>

Pin build to a specific Git commit SHA. Use `@head` to resolve the current HEAD; short SHAs are expanded from the local repo. Without `--branch` or `@BRANCH`, each VCS root uses its default branch.

</td>
</tr>
<tr>
<td>

`-P`, `--param`

</td>
<td>

Build parameters as `key=value` (can be repeated)

</td>
</tr>
<tr>
<td>

`-S`, `--system`

</td>
<td>

System properties as `key=value` (can be repeated)

</td>
</tr>
<tr>
<td>

`-E`, `--env`

</td>
<td>

Environment variables as `key=value` (can be repeated)

</td>
</tr>
<tr>
<td>

`-m`, `--comment`

</td>
<td>

Build comment

</td>
</tr>
<tr>
<td>

`-t`, `--tag`

</td>
<td>

Build tag (can be repeated)

</td>
</tr>
<tr>
<td>

`--personal`

</td>
<td>

Run as a personal build

</td>
</tr>
<tr>
<td>

`-l`, `--local-changes`

</td>
<td>

Include local changes. Accepts `git` (default), `-` (stdin), or a file path.

</td>
</tr>
<tr>
<td>

`--no-push`

</td>
<td>

Skip auto-push of branch to remote

</td>
</tr>
<tr>
<td>

`--clean`

</td>
<td>

Clean source files before building

</td>
</tr>
<tr>
<td>

`--rebuild-deps`

</td>
<td>

Rebuild all dependencies

</td>
</tr>
<tr>
<td>

`--rebuild-failed-deps`

</td>
<td>

Rebuild failed or incomplete dependencies only

</td>
</tr>
<tr>
<td>

`--reuse-deps`

</td>
<td>

Reuse existing builds as snapshot dependencies. Accepts a comma-separated list of build IDs or can be repeated. TeamCity resolves which dependency slot each build fills by its build configuration.

</td>
</tr>
<tr>
<td>

`--top`

</td>
<td>

Add to the top of the build queue

</td>
</tr>
<tr>
<td>

`--agent`

</td>
<td>

Run on a specific agent (by ID)

</td>
</tr>
<tr>
<td>

`--watch`

</td>
<td>

Watch the build after starting it

</td>
</tr>
<tr>
<td>

`-i`, `--interval`

</td>
<td>

Refresh interval in seconds when watching (default: 5)

</td>
</tr>
<tr>
<td>

`--timeout`

</td>
<td>

Timeout when watching (for example, `30m`, `1h`); implies `--watch`

</td>
</tr>
<tr>
<td>

`--dry-run`

</td>
<td>

Preview without starting

</td>
</tr>
<tr>
<td>

`--json`

</td>
<td>

Output as JSON

</td>
</tr>
<tr>
<td>

`-w`, `--web`

</td>
<td>

Open run in browser

</td>
</tr>
</table>

## Viewing run details

```Shell
teamcity run view 12345
teamcity run view 12345 --web
teamcity run view 12345 --json
```

On TeamCity 2026.3 and later, `run view` lists compatible and incompatible agents plus cloud images that can start an agent for queued runs. Incompatible entries include unmet requirements, such as a missing parameter. Large pool groups are summarized with unique reasons; the JSON result adds every entry in `compatibility`. On servers without this API, the command keeps its existing agent summary.

## Snapshot dependency tree

Visualize the snapshot dependency chain for a run with `teamcity run tree`:

```Shell
teamcity run tree 12345
```

<img src="run-tree.gif" alt="Viewing run snapshot dependency tree" border-effect="rounded"/>

Limit the depth of the tree:

```Shell
teamcity run tree 12345 --depth 2
```

Output as JSON:

```Shell
teamcity run tree 12345 --json
```

### run tree flags

<table>
<tr>
<td>

Flag

</td>
<td>

Description

</td>
</tr>
<tr>
<td>

`-d`, `--depth`

</td>
<td>

Limit tree depth (0 = unlimited)

</td>
</tr>
<tr>
<td>

`--json`

</td>
<td>

Output as JSON

</td>
</tr>
</table>

## Watching a run

Watches (including `run start --watch` and `run restart --watch`) and `run log --follow`
report their lifecycle using the [program status sequence](https://www.superlogical.com/rex/docs/build/program-status)
(OSC 7501). Supporting terminals such as Rex show working, successful, or failed status.
Stopping observation reports idle and leaves the build running. A watch timeout or connection
error reports an observation failure, not a failed build.

Artifact downloads also report working and then done or error once downloading starts.

Reports go only to terminal stderr, including with `--quiet`; they are suppressed for
`--json`, CI, and `TERM=dumb`. Other terminals ignore the sequence. Exit codes are unchanged:
stopping observation can still return zero, so zero alone does not prove the build succeeded.

Monitor a running build with live updates:

```Shell
teamcity run watch 12345
```

Stream build logs while watching:

```Shell
teamcity run watch 12345 --logs
```

<img src="run-watch-logs.gif" alt="Watching a build with live log streaming" border-effect="rounded"/>

Set a custom refresh interval or timeout:

```Shell
teamcity run watch 12345 --interval 10
teamcity run watch 12345 --timeout 30m
```

Use `--quiet` for minimal output that shows only state changes and the final result:

```Shell
teamcity run watch 12345 --quiet
```

Use `--json` to wait for the build to complete and output the final result as JSON (useful for scripting):

```Shell
teamcity run watch 12345 --json
```

### run watch flags

<table>
<tr>
<td>

Flag

</td>
<td>

Description

</td>
</tr>
<tr>
<td>

`-i`, `--interval`

</td>
<td>

Refresh interval in seconds

</td>
</tr>
<tr>
<td>

`--logs`

</td>
<td>

Stream build logs while watching

</td>
</tr>
<tr>
<td>

`--quiet`

</td>
<td>

Minimal output — only state changes and result

</td>
</tr>
<tr>
<td>

`--json`

</td>
<td>

Wait for completion and output result as JSON

</td>
</tr>
<tr>
<td>

`--timeout`

</td>
<td>

Stop watching after this duration (for example, `30m`, `1h`)

</td>
</tr>
</table>

## Viewing build logs

View the log output from a run:

```Shell
teamcity run log 12345
```

View the log for the latest run of a specific job:

```Shell
teamcity run log --job MyProject_Build
```

<img src="run-log.gif" alt="Viewing build logs" border-effect="rounded"/>

Show failure diagnostics: build problems, failed tests with full stack traces, and whether each failure is new or pre-existing:

```Shell
teamcity run log 12345 --failed
```

Bypass the pager and output raw text:

```Shell
teamcity run log 12345 --raw
```

Stream the log in real-time until the build finishes:

```Shell
teamcity run log 12345 --follow
```

Show the last 50 log messages:

```Shell
teamcity run log 12345 --tail 50
```

Output the log as JSON:

```Shell
teamcity run log 12345 --json
```

Open the build log in your browser:

```Shell
teamcity run log 12345 --web
```

> The log viewer uses a pager by default. Use `/` to search, `n`/`N` to navigate matches, `g`/`G` to jump to the top or bottom, and `q` to quit.
>
{style="tip"}

## Canceling a run

Cancel a running or queued build:

```Shell
teamcity run cancel 12345
teamcity run cancel 12345 --comment "Canceling for hotfix"
```

Use `--yes` to skip the confirmation prompt:

```Shell
teamcity run cancel 12345 --yes
```

## Restarting a run

Restart a run with the same configuration:

```Shell
teamcity run restart 12345
teamcity run restart 12345 --watch
teamcity run restart 12345 --timeout 30m
teamcity run restart 12345 --web
```

## Artifacts

### Listing artifacts

List artifacts from a run without downloading them:

```Shell
teamcity run artifacts 12345
teamcity run artifacts --job MyProject_Build
teamcity run artifacts 12345 --path html_reports/coverage
teamcity run artifacts 12345 --json
```

### Downloading artifacts

Downloads stay within the selected output directory, including when existing directories contain symlinks. Each file is staged before replacing its destination, so a failed or incomplete download preserves the previous file. A destination file symlink is replaced, not followed.

Download artifacts from a completed run:

```Shell
teamcity run download 12345
teamcity run download 12345 --path build/assets
teamcity run download 12345 -o ./artifacts
teamcity run download 12345 --artifact "*.jar"
teamcity run download 12345 --path build/assets -a "*.js"
teamcity run download 12345 --timeout 30m
```

The `--timeout` flag sets the maximum time for the entire download operation (default: `10m`). Use longer values for large artifact sets, for example `--timeout 1h`.

## Test results

Show test results from a run:

```Shell
teamcity run tests 12345
teamcity run tests --job MyProject_Build
```

Show only failed tests, excluding muted failures:

```Shell
teamcity run tests 12345 --failed
```

Show only muted failed tests:

```Shell
teamcity run tests 12345 --muted
```

<img src="run-tests.gif" alt="Viewing test results" border-effect="rounded"/>

Limit the number of results:

```Shell
teamcity run tests 12345 --limit 50
teamcity run tests 12345 --json
```

### Test history across builds

Pass `--test NAME` to follow a single test across builds instead of inspecting one
run. Use it to check whether a test is flaky. Scope it to a job, or leave `--job` off
for a server-wide history:

```Shell
teamcity run tests --job MyProject_Build --test com.acme.FooTest.bar
teamcity run tests --test com.acme.FooTest.bar
```

The test name is shown once as a header and each build becomes a row; the trailing
`TESTS:` summary doubles as a pass-rate. `--failed`/`--muted` narrow the history, and
`--json` emits the raw occurrence array for your own flakiness analysis:

```
TEST: com.acme.FooTest.bar

BUILD   STATUS  DURATION  BRANCH
#1234   PASS    1s        main
#1233   FAIL    1s        main
#1232   PASS    1s        feature/x

TESTS: 60 passed, 40 failed
```

## VCS changes

Show the VCS commits included in a run:

```Shell
teamcity run changes 12345
```

Show commits only (without file listings):

```Shell
teamcity run changes 12345 --no-files
teamcity run changes 12345 --json
```

## Comparing runs

Compare two runs side-by-side and highlight what changed between them: status, duration, agent, parameters, test results, problems, and VCS changes:

```Shell
teamcity run diff 12345 12346
```

<img src="run-diff.gif" alt="Comparing two runs" border-effect="rounded"/>

If only one run ID is given, the CLI compares it against the previous finished run of the same job:

```Shell
teamcity run diff 12345
```

### Diffing build logs

Pass `--log` to compare the two build logs as a colored unified diff. Timestamps, temp paths, and noisy git progress lines are normalized so the diff focuses on real content:

```Shell
teamcity run diff 12345 12346 --log
teamcity run diff 12345 12346 --log -U5            # 5 lines of context
```

The output is piped through your pager (`$PAGER`, defaults to `less`). Strip colors and pipe to an external diff viewer for richer rendering:

```Shell
teamcity run diff 12345 12346 --log --no-color | delta
teamcity run diff 12345 12346 --log --no-color | diff-so-fancy
```

### Other forms

Open both runs in the browser:

```Shell
teamcity run diff 12345 12346 --web
```

Machine-readable output for scripts:

```Shell
teamcity run diff 12345 12346 --json
```

## Pinning runs

Pin a run to prevent it from being cleaned up by retention policies:

```Shell
teamcity run pin 12345
teamcity run pin 12345 --comment "Release candidate"
```

Remove the pin:

```Shell
teamcity run unpin 12345
```

## Tagging runs

Add tags to a run for categorization and filtering:

```Shell
teamcity run tag 12345 release
teamcity run tag 12345 release v2.0 production
```

Remove tags:

```Shell
teamcity run untag 12345 release
teamcity run untag 12345 release v2.0
```

## Comments

Set a comment on a run:

```Shell
teamcity run comment 12345 "Deployed to production"
```

View the current comment:

```Shell
teamcity run comment 12345
```

Delete the comment:

```Shell
teamcity run comment 12345 --delete
```

<seealso>
    <category ref="reference">
        <a href="teamcity-cli-commands.md">Command reference</a>
    </category>
    <category ref="user-guide">
        <a href="teamcity-cli-managing-build-queue.md">Managing the build queue</a>
        <a href="teamcity-cli-managing-jobs.md">Managing jobs</a>
        <a href="teamcity-cli-scripting.md">Scripting and automation</a>
    </category>
</seealso>
