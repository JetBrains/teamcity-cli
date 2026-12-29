[//]: # (title: Usage statistics)

<show-structure for="chapter" depth="2"/>

<tip>

**Just want to opt out?** Set `DO_NOT_TRACK=1` in your shell, or run `teamcity config set analytics false`.

</tip>

TeamCity CLI sends anonymous usage statistics to JetBrains to show which commands people use and where they fail. Every value is a fixed enum or a numeric count. The CLI usage statistics collection never transmits free-form strings, identifiers, or anything you typed.

## What is collected in CLI usage statistics

**Once per CLI invocation** (a "session" event):

- CLI version, TeamCity server version (for example, `2026.1`), and server type (`cloud` or `on_prem`).
- OS (`darwin`, `linux`, `windows`, `freebsd`, `other`) and CPU architecture (`amd64`, `arm64`, `386`, `other`).
- The CI system the CLI is running inside, if any: `github_actions`, `gitlab`, `jenkins`, `circleci`, `buildkite`, `azure`, `travis`, `teamcity`, `other`, or `none`.
- The AI coding agent that invoked the CLI, if any, as one of the agent names [instill](https://github.com/tiulpin/instill/blob/main/agents.go) supports with `-` replaced by `_` (for example `claude_code`, `cursor` or `codex`), `cowork`, `other`, or `none`.
- How you authenticated: `keyring`, `env`, `build_properties`, `guest`, or `none`. The token itself is never sent.
- Whether the working directory has a `teamcity.toml` linked-project file (a boolean).
- A randomly-generated session ID that rotates after 30 minutes of inactivity. The ID is hashed locally before it leaves your machine.

**Once per command** (a "command" event):

- The command you ran, mapped to a fixed enum: `run.list`, `pipeline.validate`, `agent.term`, and so on. Anything outside the enum collapses to `other`.
- Whether `--json` was used.
- Whether the command ran with git context (one of `--local-changes`, `--branch=@this`, `--revision=@head`).
- Whether a `teamcity.toml` link file was used to resolve the project or job.
- The total number of flags you set (count only, not the values).
- Exit code (`0`, `1`, `2`), duration in milliseconds, and an error category if the command failed: `auth`, `permission`, `not_found`, `network`, `validation`, `read_only`, `internal`, or `none`.

**For specific command groups** (build runs, agent sessions, pipeline operations, skill install/update, skill guide reads, REST API calls, login, link) the CLI also records some booleans and counts, for example, `is_personal` for `run start`, `error_count` for `pipeline validate`, `had_timeout` for `agent term`, and for `skill guide` the bundled skill name and whether the agent read the overview or a topic. The full schema is in [`internal/analytics/scheme.go`](https://github.com/JetBrains/teamcity-cli/blob/main/internal/analytics/scheme.go).

**During `teamcity onboard`** the CLI also records:

- Which supported AI agents it found (one boolean each for Claude Code, Codex, and Junie).
- Whether the agent you picked would run TeamCity CLI commands in its sandbox, and how that step ended: `not_sandboxed`, `allowed`, `declined`, or `allow_failed`.
- Whether the onboarded repository is your own or a sample (`own` or `demo`), which agent it launched, and how the hand-over to the agent ended, for example `success`, `handover_declined`, or `agent_interrupted`.

## What is not collected in CLI usage statistics

- Tokens, passwords, SSH keys, or anything stored in the keyring or `config.yml`.
- Your TeamCity server URL, hostname, or IP address. The URL is used only as a local cache key in `~/.config/tc/.analytics/server-info.json` so the CLI can remember which server version it last saw; the URL itself never leaves your machine.
- Repository contents, build logs, build numbers, or arguments you pass to commands.
- Project, job, build, agent, pipeline, VCS-root, pool, or connection names or IDs.
- Usernames, emails, branch names, file paths, or commit SHAs.

**Nothing in the CLI usage statistics can be used to identify you, your organization, your servers, or your repositories.** Every value goes through a published enum or numeric validator before it leaves your machine, so strings cannot be sent by accident.

## Server-side statistics collection for the `onboard` command

The `teamcity onboard` command uses your local AI agent to set up a pipeline in TeamCity on your behalf. During the command's execution, the following data is sent to the TeamCity server:

- That the CLI was successfully authenticated.
- The ID of each pipeline the agent creates with `teamcity pipeline create`, and whether the repository is your own or a sample (`own` or `demo`).
- The ID of each run the agent starts with `teamcity run start`, and whether the repository is your own or a sample (`own` or `demo`).

The server records this data in its own usage statistics, with your TeamCity user ID, only if usage statistics collection is enabled on the server. On TeamCity Cloud, if you haven't consented to usage statistics collection at the user level, the server records it without your user ID.

The CLI sends this data only while `teamcity onboard` runs, and not at all if you opt out of CLI usage statistics as described below.

## How to opt out

The CLI checks these settings in this order:

**Environment variable** (one-shot or per session):

```Shell
export DO_NOT_TRACK=1
# or, equivalently
export TEAMCITY_ANALYTICS=0
```

`DO_NOT_TRACK` follows the [industry convention](https://donottrack.sh/) used by other CLI tools. Either variable wins over the config file.

**Configuration** (persistent):

```Shell
teamcity config set analytics false
```

To re-enable later:

```Shell
teamcity config set analytics true
```

## Where the data goes

Through the JetBrains FUS (Feature Usage Statistics) pipeline, which IntelliJ-based IDEs also use. Retention and processing details: [JetBrains Product Data Collection Terms](https://www.jetbrains.com/legal/docs/terms/product_data_collection/).

<seealso>
    <category ref="user-guide">
        <a href="teamcity-cli-configuration.md">Configuration</a>
    </category>
</seealso>
