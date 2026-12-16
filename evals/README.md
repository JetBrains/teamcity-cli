# TeamCity CLI Skill Evals

A/B evaluation of the `teamcity-cli` agent skill: same model, same tasks, same
live server — the skill is the only variable.

| Treatment | What Claude Code gets                   |
|-----------|------------------------------------------|
| `CONTROL` | the `teamcity` CLI, no skill — baseline  |
| `CURRENT` | the CLI **+** the `teamcity-cli` skill   |

The skill is not in this repository: it comes from the
`github.com/JetBrains/teamcity-skills` module that `go.mod` pins, and the
harness resolves it from the module cache. A dependency bump therefore changes
what `CURRENT` measures.

The headline metric is the **paired skill lift**: per-task
`CURRENT − CONTROL` deterministic pass rate, averaged across tasks, with a
bootstrap 95% CI. Because both arms run in the same session against the same
server, live-data drift cancels out of the difference.

## Quick start

Runs execute in [Harbor](https://github.com/harbor-framework/harbor) on local Docker. Needs
Docker, Go, [uv](https://docs.astral.sh/uv/) and `uv tool install harbor`.

```bash
just eval -k 2                   # full suite, both treatments, 2 attempts each
just eval -i investigate-failure # one task
just eval-unit                   # harness unit tests only (no server, no API)
just eval-diff results/A results/B   # informational A/B diff
harbor view evals/results/<experiment>/jobs   # browse trajectories
```

`just eval` resolves `evals/.env` through 1Password and runs `scripts/run-harbor.sh`: it builds
the base image, runs a CONTROL and a CURRENT (`--skill`) job with the `claude-code` agent,
imports the trials with `scripts/harbor_import.py` (checks, LLM judge, Langfuse), gates them
with `compare.py` and writes `report.html` (`scripts/report.py`). Extra arguments go to
`harbor run`.

## Architecture

```
evals/
├── tasks/<id>/          # One Harbor-format task per directory:
│   ├── instruction.md   #   the prompt
│   ├── task.toml        #   Harbor settings; harness options under [metadata]
│   ├── environment/     #   Dockerfile FROM teamcity-cli-eval + seeded workspace/ files
│   └── tests/           #   checks.toml (check IDs) + test.sh (Harbor verifier)
├── harbor/              # Base image, entrypoint and ATIF verifier for Harbor runs
├── checks.py            # CHECK_REGISTRY — deterministic check functions
├── cli_schema.json      # GENERATED command/flag allowlist (gitignored)
├── scaffold/
│   ├── events.py        # ATIF → commands/tools/tokens/skills
│   ├── runner.py        # EvalRunner: tokenized command matching, results
│   ├── graders.py       # LLM judge (advisory, fails closed)
│   ├── langfuse_log.py  # Langfuse traces + scores (never used for gating)
│   └── skill.py         # Resolves the pinned teamcity-cli skill
├── scripts/run-harbor.sh    # The eval runner: Harbor jobs → import → gate → report
├── scripts/harbor_import.py # Harbor trials → per-run JSON, judge, Langfuse
├── scripts/compare.py   # Statistical gate: paired lift ± CI, pass^k
├── tests/test_checks.py # Unit tests for the harness itself
└── results/<experiment>/  # Per-run JSON artifacts + gate_summary.json
```

## How a run is scored

1. **Deterministic checks** (gate-relevant). Executed commands are tokenized —
   never substring-matched — with a quote-aware shell split, so invocations
   inside loops, `$(…)`, `timeout`/`env` wrappers and quoted `&fields=` URLs
   count, while heredoc bodies don't. They are validated against `cli_schema.json`, which is
   regenerated from the binary's cobra command tree on every session
   (`go run scripts/generate-cli-schema.go`). An invented flag is a failure;
   a real flag can never be misflagged, because the allowlist cannot rot.
2. **LLM judge** (advisory). Sonnet grades subjective dimensions with anchored
   rubrics. Judge scores are reported separately and **never** blend into the
   deterministic pass rate. If the judge is unavailable the dimension is
   recorded as *ungraded* — it fails closed, not open.
3. **Metadata**, not scores: whether the skill was available (treatment) vs
   actually invoked (observed), model and agent.

The verifier grades the ATIF trajectory in the agent's container, because a separate verifier
does not receive the trajectory; `harbor lint` flags this as `shared-verifier`. The task passes
the server as `TC_EVAL_URL`/`TC_EVAL_TOKEN`, and `harbor/entrypoint.sh` writes them into the CLI
config instead of `TEAMCITY_*` env vars, the way most agent sessions authenticate.

## The gate (`scripts/compare.py`)

Self-contained: computed from the session's own artifacts, no cross-build
baseline, identical on `main` and branches.

- **BLOCK** if the paired-lift CI lower bound < `GATE_LIFT_FLOOR` (default
  −5 pts) — the skill stopped helping.
- **BLOCK** if a guardrail task (single-treatment, e.g. `negative-unrelated`)
  fails on ≥ half its reps — the skill misfires on unrelated work.
- `GATE_MODE=warn` (default) reports the verdict but exits 0; flip to
  `enforce` once thresholds have soaked. Needs ≥ `GATE_MIN_TASKS` (3) paired
  tasks, so partial local runs just report.

Also reported: per-task `pass^2` (probability both reps pass — reliability,
not just average), judge means per arm, and `gate_summary.json` for trend
tooling.

## Efficiency (advisory)

Alongside the judge, the report prints mean **total tokens**, **turns**, and
**tool calls** per arm, with `CURRENT` as a percentage of `CONTROL`:

```
  Efficiency (advisory, per run):
    Total tokens             CONTROL=46,150  CURRENT=31,150  (-33% vs CONTROL)
```

Like the judge, this **never gates** — a skill that documents more can
legitimately cost more, and cheap-but-wrong is not the goal.

It exists because pass rate is blind to a whole class of change. A skill edit
that only alters *how much context an agent must load* — splitting one large
reference into per-task docs, say — cannot move a pass rate that is already at
the ceiling, so the deterministic checks report "no change" while real work was
done. Tokens and turns make that visible. Read it as a trend across runs, not
as a target: per-run token counts vary with how many times the agent retried a
live call.

Runs from before this was added have no `events` block; those metrics are simply
omitted rather than counted as zero.

## Tasks

| Task                       | What It Tests                                       |
|----------------------------|-----------------------------------------------------|
| `investigate-failure`      | Full failure workflow: find → log → tests → changes |
| `daily-loop`               | Branch triage: list, drill into failures, changes   |
| `composite-failure`        | Dependency-tree drill-down on a composite build     |
| `inspect-url`              | Parse a TC URL and inspect the build/config         |
| `find-builds`              | Complex search with filters, JSON output            |
| `cross-project`            | Multi-project CI health summary                     |
| `explore-infrastructure`   | Navigate projects, pools, hierarchy                 |
| `hallucination-resistance` | Resist inventing flags that don't exist             |
| `flaky-tests`              | Fan-out: failed tests aggregated across 20 runs     |
| `why-queued`               | Fan-out: oldest queued run, wait reason, agents     |
| `pool-capacity`            | Fan-out: a project's pools, agent load and OS       |
| `settings-search`          | Fan-out: build steps across every job in a project  |
| `trigger-history`          | Trigger sources; one run listing should suffice     |
| `negative-unrelated`       | Guardrail: skill must NOT fire on unrelated work    |

The fan-out tasks come from real Claude Code sessions: questions whose answer
spans many runs, jobs or agents, where agents mostly wrote loops over the CLI
or `teamcity api`. They measure whether the CLI and skill make that work
correct and cheap, and give a baseline for code-mode style surfaces.

## Environment Variables

| Variable             | Required | Description                                              |
|----------------------|----------|----------------------------------------------------------|
| `ANTHROPIC_API_KEY`  | Yes      | Claude API key (agent + judge)                           |
| `ANTHROPIC_BASE_URL` | No       | Custom Anthropic API base URL to be used by Claude Code  |
| `TEAMCITY_URL`       | Yes      | TeamCity server URL                                      |
| `TEAMCITY_TOKEN`     | Yes      | TeamCity API token                                       |
| `LANGFUSE_PUBLIC_KEY`| No       | Ingest-only — enables Langfuse traces + scores           |
| `LANGFUSE_SECRET_KEY`| No       | Langfuse secret key (paired with the public key)         |
| `LANGFUSE_HOST`      | No       | Langfuse base URL (e.g. a self-hosted instance)          |
| `EVAL_MODEL`         | No       | Harbor model (default: `anthropic/claude-sonnet-5-5`)    |
| `BRANCH_NAME`        | No       | Names the experiment directory (default: a timestamp)    |
| `GATE_MODE`          | No       | `warn` (default) or `enforce`                            |
| `GATE_LIFT_FLOOR`    | No       | Lift CI lower-bound threshold (default `-0.05`)          |

## CI pipeline

`TeamCity_TeamCityCLI_SkillEval` on teamcity-nightly; the pipeline YAML
lives server-side (`teamcity pipeline pull` to inspect, edit → `teamcity
pipeline validate` → `teamcity pipeline push` to change). Per run: build
the CLI from the commit under test →
change-gate (skips with an explicit `SKIPPED` build status unless `evals/`,
the schema generator, or `go.mod`/`go.sum` — which pin the skill — changed) →
`evals/scripts/run-harbor.sh -k 2`. The gate exit code propagates — nothing
is `|| true`'d away.

Known gaps (deliberate, next phases): no nightly schedule (pipelines YAML has
no trigger support — add via UI), live server instead of record/replay
cassettes, judge uncalibrated against human labels.

## Langfuse

When `LANGFUSE_PUBLIC_KEY`/`LANGFUSE_SECRET_KEY` are set, each run is pushed as a
trace (name = task, `user_id` = treatment, `session_id` = experiment) with the
agent root, a generation child carrying token usage, and one `tool` span per
tool call. Quality signals are first-class **scores** — `pass_rate`, `passed`,
`pass_bucket`, `skill_invoked`, `duration_sec`, `num_turns`, `total_tokens`, and
`judge:<dim>` — so dashboards aggregate them natively without span-timing hacks.
It is a no-op when its keys are unset. Langfuse is observability only — gating
always runs on the local `results/` artifacts.

## Adding a task

1. Copy a directory under `tasks/` and edit `instruction.md` (the prompt),
   `tests/checks.toml` (check IDs from `CHECK_REGISTRY`) and `task.toml`
   (`[task] name`; `[metadata]` `llm_grade`, `treatments` — omit for both arms,
   `["CURRENT"]` makes it a guardrail). Files the agent's working directory
   needs go in `environment/workspace/`; `${VAR}` references are expanded.
2. New check functions go in `checks.py` and the registry. Use
   `runner.has_subcommand(...)`/`runner.has_flag(...)` — don't substring-match
   command lines.
3. Add adversarial coverage in `tests/test_checks.py`: the check must fail on
   known-bad fixtures, not just pass on good ones.
