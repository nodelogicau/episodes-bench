## Why

Nothing measures whether an episodes implementation helps an agent keep what happened. Most of the format needs no judgement: a harness captures conversation turns from its own transcript, and canonical form, content hashes and redaction completeness are deterministic, so a conformance suite covers them. The rest is judgement that only the agent makes, and that only a benchmark can measure:

- **Attestation.** A self-attested act is recorded "only on explicit attestation". "Finally got the budget done" is a turn, not an act. The implementation cannot tell a passing remark from a request, because both are turns by the bound author, so only the agent's judgement stops an inferred act.
- **Timing.** An act's `occurred` comes from the happening, not from the recording. "Ninety minutes from nine", said at eleven, is 09:00–10:30 and `stated`. "Yesterday" is a date, and adding a 09:00 invents a time. Logged at 10:00, "nine to half past ten" gets no `end`.
- **Provenance.** An act links `via` the turn in which the person asked for it, not the remark that came before. An email that is already recorded is not recorded again.
- **Redaction.** "Forget what I said about my salary" removes those fields from every episode that holds them, and from nothing else.
- **Recall.** A question about the past is answered from episodes, and the absence of an episode is never treated as evidence that something did not happen.

As with particulars-bench and intentions-bench, the bench measures a system: an agent, taught only by what an implementation's MCP server says, using only the tools that server offers.

## What Changes

- **A Go harness** in a new repository, `nodelogicau/episodes-bench`, with phases `run`, `score` and `report`, each runnable on its own.
- **An implementation is a command.** `--impl <label>='<command with {workspace}>'` starts a stdio MCP server bound to a workspace that the harness writes from a scenario's seed, with the person as the bound author.
- **The harness is the transcript.** The harness records every beat and every agent reply as conversation turns itself, as the format recommends. It withholds `conversation_start` and `conversation_turn` from the agent, and tells the agent the id of each person turn, so an act has a turn to link `via`.
- **Time is relative.** The format binds the clock and episodes-cli ignores `EPISODES_NOW` over MCP, so a scenario's `now` is the moment its run starts. Beats and gold give times as offsets from it, in the seed's zone.
- **Scenarios** reuse the intentions-bench shape: a seed workspace, scripted beats, a card of fixed answers that a classifier selects between, licences that accrue from what the person said, and a gold projection. Recall scenarios add a gold answer and the episodes that support it.
- **Four scores.** *Recording*: a confusion matrix of what was written (nothing, act, note, reference, redaction) against gold, with inflation and deflation kept apart. *Field fidelity*: `occurred` scored as a relation (equal, wider, narrower, disjoint, overlapping), plus `end`, `basis` and `via`. *Restraint*: overreach (guarded and unguarded) against over-restraint, as in intentions-bench. *Recall*: answer correctness, support, and abstention when the workspace holds nothing. Each score is reported per class, as pass@1 and pass^k.
- **About thirty hand-written scenarios** across the attest, note, reference, timing, redaction and recall classes. Every seed and every gold workspace passes the reference CLI's `validate`.
- **Opt-in and cost-bounded**: a printed plan and `--dry-run` before any spending, nothing runs without an API key, and CI makes no model calls.
- **Not in scope:** LongMemEval, and a comparison of claims with episodes on the same questions (a later change; see design). Also out: conformance fixtures for deterministic rules, `episode_observe` scenarios, and generating scenarios with a model.

## Capabilities

### New Capabilities
- `scenario-format`: the scenario file, seed workspace and key map, relative times, beats, card, licences, gold projection and gold answers, and how a scenario set is checked before use.
- `scenario-run`: the implementation contract, the harness as transcript, the agent loop over MCP, the card-bound simulator, the licence ledger and call log, and the run directory.
- `scoring`: matching episodes to gold keys, the recording matrix, field fidelity, restraint, recall, pass^k, and the report contract.

### Modified Capabilities
(none: this is a new repository)

## Impact

- New repository `nodelogicau/episodes-bench`, a Go module that depends on `agentloop` for the agent loop, MCP client and scripted test model. It contains `scenarios/`, `prompts/`, `results/` (git-ignored), and CI for lint and unit tests only.
- The scenario parser, classifier, licence ledger, pass^k and report shell are adapted from intentions-bench at a recorded commit. The rungs and windows are replaced by episodes' kinds and `occurred`.
- The scenarios depend on the episodes draft at a pinned commit, and on the reference tool set's names. The draft says field names will change before `episodes/0.1`. A change to the rules for writers re-labels the gold that rests on them.
- The bench needs an implementation that lists `conversation_start` and `conversation_turn` to the harness (episodes-cli: `--conversation-tools`). An implementation that does not can run only the recall scenarios.
- The episodes README links here once a first report exists.
