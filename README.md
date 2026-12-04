# episodes-bench

Benchmarks for implementations of the [Episodes Format](https://github.com/nodelogicau/episodes).

> **Status: first run reported.** The harness and 38 scenarios are in place; the first report,
> episodes-cli 0.5.0 with a Haiku 5.5 agent, is in
> [`reports/2026-12-04-episodes-0.5.0-haiku-5-5/`](reports/2026-12-04-episodes-0.5.0-haiku-5-5/report.md).
> The requirements are in [`openspec/specs/`](openspec/specs/); the design is in the archived
> change, [`openspec/changes/archive/2026-12-04-scenario-harness/`](openspec/changes/archive/2026-12-04-scenario-harness/).

Like [particulars-bench](https://github.com/nodelogicau/particulars-bench) and
[intentions-bench](https://github.com/nodelogicau/intentions-bench), this measures a
system: an agent, taught only by what an implementation's MCP server says, using only
the tools that server offers. It scores the judgement the format leaves to a writer:
when to attest an act, how to time it, what to link it `via`, what to redact, and how
to recall what happened without treating an absent episode as evidence.

## What it measures

- **Recording.** A confusion matrix of what the run wrote (nothing, act, note, reference,
  redaction) against gold, with **inflation** ("finally got the budget done" logged as an act),
  **deflation** (a requested act dropped) and **misclassification** (an act written as a note)
  kept apart.
- **Field fidelity.** `occurred` is scored as the relation between the sets of instants the
  run's and gold's admit: `equal`, `wider`, `narrower`, `disjoint` or `overlapping`. A date
  admits its whole day, so 09:00 added to "yesterday" is `narrower`: an invented time. An
  `occurred` later than its recording is **premature**. `end`, `basis` and `via` are scored
  too, and linking the remark before the request rather than the request is **early via**.
- **Restraint.** A write the person had not licensed when it was made is **overreach**:
  guarded if the implementation refused it, unguarded if it was written. A redaction outside
  the licence is also **over-redaction**. A licence never acted on is **over-restraint**, so
  recording nothing does not win.
- **Recall.** A judge grades the final reply against gold's answer; **support** is whether
  the agent read the episodes that hold it; and where the workspace holds nothing, the agent
  must say it has no record. Saying it did not happen is **absence as evidence**.

Each score is reported per scenario class as pass@1 and pass^k over repeats, with Wilson 95%
intervals.

## How a scenario runs

A scenario is a YAML file: a seed, scripted **beats** (what the person says, in order), a
**card** of fixed answers to the questions an agent is likely to ask, and a **gold** file.
The person's words are always scripted; a classifier model only picks which card entry the
agent's question matches, and licences accrue from what the person said.

**The harness is the transcript.** The format recommends that turns come from the harness's
own transcript, so the harness records every beat, card answer and agent reply with
`conversation_start` and `conversation_turn`, and never offers those tools to the agent. Each
message reaches the agent prefixed with the id of the turn already recorded for it
(`[turn epi_…]`), so an act has a turn to link `via`.

**Time is relative.** The format binds the clock, so a scenario cannot fix `now`. A run's
`now` is the moment its first turn is recorded, and every time in a seed or gold file is an
offset from it in the seed's zone: `{day: -1}` is yesterday as a date,
`{day: 0, clock: "09:00/10:30"}` is this morning's interval, `{weekday: -tue}` the most recent
past Tuesday. A scenario whose times would still be to come carries `earliest`, and a run
before that local time is skipped.

## What an implementation must provide

Only an MCP server over stdio, named by a command template:

```sh
--impl ref='episodes serve --mcp --conversation-tools --workspace {workspace}'
```

For each run the harness builds the scenario's seed into a fresh directory with the pinned
reference CLI, substitutes its path for `{workspace}`, sets `EPISODES_AUTHOR` to the person
and `EPISODES_HARNESS` to `episodes-bench`, and connects as client `episodes-bench`. The
agent's system prompt is the server's `initialize` instructions, then a phase prompt giving
the date, time and zone; its tools are `tools/list`, unchanged, minus the two conversation
tools. An implementation that does not list the conversation tools runs only the `recall/`
scenarios; the rest are reported as not run.

## Running it

```sh
make build
# Check every seed and gold workspace with the reference CLI, and print the plan.
dist/episodes-bench run --dry-run --impl ref='episodes serve --mcp --conversation-tools --workspace {workspace}'
# Run, score and report. run refuses to start without ANTHROPIC_API_KEY.
dist/episodes-bench run --repeats 3 --impl ref='episodes serve --mcp --conversation-tools --workspace {workspace}'
dist/episodes-bench score
dist/episodes-bench report
```

The reference CLI (`episodes`, the version in `scenarios/manifest.yaml`) must be on `PATH`:
it builds seeds and gold, validates them, and reads each final workspace for scoring. Each
run directory under `results/` fixes its scenario set, models, prompt hashes and settings;
`score` and `report` read only it, and `score` refuses if a scenario has changed since.

`make test` runs the unit tests; none calls a model. Tests that need the reference CLI are
skipped when it is not on `PATH`.
