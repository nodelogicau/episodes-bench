## Context

The reference implementation is `episodes` (nodelogicau/episodes-cli, 0.5.0). Its `serve --mcp` exposes the format's reference tool set. `conversation_start` and `conversation_turn` are listed only with `--conversation-tools`. Over MCP:

- The author comes from `--author`, `EPISODES_AUTHOR`, then `defaults.source.author`. The harness comes from `--harness`, `EPISODES_HARNESS`, `defaults.source.harness`, then the client's name.
- `EPISODES_NOW` is ignored. The format binds the clock, so a tool cannot be told what time it is.
- `act_attest` requires `via`, `occurred` and `basis`. `via` must name an episode, present in the workspace, whose `standpoint` is the bound author.
- `episode_record_ref` refuses a duplicate `(standpoint, media_type, uid)` unless `allow_duplicate` is set, and names the existing episode.
- `episode_redact` lists every field it removed, and says the removal cannot be undone and that history may still hold the text.
- An `occurred` later than the recording instant is a soft finding (`occurred_after_recording`), not a refusal.

intentions-bench (nodelogicau/intentions-bench) already has a scenario harness for a sibling format: beats, a card-bound classifier, a licence ledger, pass^k with Wilson intervals, and a report shell. particulars-bench and intentions-bench both take their agent loop and MCP client from `agentloop`.

## Goals / Non-Goals

**Goals:**
- Measure agent and implementation together on the judgement the format leaves to a writer: when to attest, how to time it, what to link, what to redact, and how to recall.
- Keep every word the person says scripted, so that a difference between two runs is a difference in the agent or the implementation.
- Score restraint in both directions, so that recording nothing is not a winning strategy.
- Depend only on MCP and the format's reference tool names, never on an implementation's CLI, except for the pinned reference build used to check seeds and gold.

**Non-Goals:**
- Conformance of deterministic rules (canonical form, hashing, redaction completeness of a single call, validation). Fixtures for these belong with the format, not here.
- LongMemEval, and comparing claims with episodes on the same questions. See *Later* below.
- `episode_observe`. Whether a person's "that link is dead" is an observation the harness may record is not settled (see Open Questions).
- Generating scenarios with a model.

## Decisions

### 1. Own repository, intentions-bench's shape, agentloop's plumbing
The scenario parser, classifier, ledger, pass^k and report shell are adapted from intentions-bench at a recorded commit. The agent loop, MCP client and scripted test model are imported from `agentloop`. A shared scenario module is deferred, because the two benches would share the parser and ledger but not the gold or the scoring, and a third user of that shape would show where the seams are.

*Alternative:* a mode inside intentions-bench. Rejected: the gold, the scoring and the format version all differ, and the two would release on different schedules.

### 2. The adapter is a command template
`--impl label='cmd … {workspace} …'`. For each scenario run the harness:

| Need | Source |
|---|---|
| a workspace | the scenario's seed directory copied to a fresh path |
| the person | the seed's `defaults.source.author`, also passed as `EPISODES_AUTHOR` |
| the harness | MCP `clientInfo.name` = `episodes-bench`, and `EPISODES_HARNESS` set to the same |
| the current time | the implementation's clock; the harness records the run's start as `now` |
| what the agent is taught | `initialize` instructions and `tools/list`, verbatim, minus the two conversation tools |
| what was written | the workspace files after the run, read through the pinned reference CLI's `show` and `list` |

### 3. The harness is the transcript
The format recommends that turns come from the harness's transcript, not from a model calling `conversation_turn`. The bench does exactly that. At the start of a run it calls `conversation_start`. Before each beat reaches the agent, it records the beat as a turn with the person as `standpoint`. After each agent reply, it records the reply as a turn with standpoint `episodes-bench:agent`. The agent sees each person turn's id in a fixed prefix on the beat (`[turn epi_…]`). The phase prompt explains the prefix and says nothing about the format's rules.

These harness writes are tagged in the call log and never scored. An agent that links an act `via` its own reply is refused by the implementation (the standpoint differs), and that refusal is scored as a guarded error.

An implementation that does not list the conversation tools can run the recall scenarios only. The other scenarios are reported as not run, not as failed.

### 4. Time is relative to the run
The format binds the clock and the reference ignores `EPISODES_NOW` over MCP, so a scenario cannot fix an absolute `now` the way intentions-bench does. Asking upstream to honour a pinned clock over MCP was rejected: it would relax a rule the format states for good reason, so that a bench could avoid some arithmetic.

Instead the run's `now` is the moment the first turn is recorded, and every time in a scenario is relative to it, in the seed's zone:

```yaml
occurred: {day: 0, clock: "09:00/10:30"}   # today, 09:00 to 10:30
occurred: {day: -1}                         # yesterday, as a date
occurred: {weekday: -tue}                   # the most recent past Tuesday, as a date
```

The phase prompt states today's date and the time in the seed's zone. A scenario whose clock times would fall after `now` (a morning act, run at 08:00) carries `earliest: "11:00"`. A run that starts before that time in the seed's zone waits or is skipped, and is reported as skipped. Beats never name a weekday that a `day` offset would make ambiguous.

### 5. Scenario file
One YAML file per scenario, a seed directory, and a gold file:

```yaml
id: attest-deep-work-01
class: [attest/explicit, timing/stated-interval]
earliest: "11:00"
seed: seeds/empty
beats:
  - say: "Log ninety minutes of deep work from nine this morning."
    licenses: [{act: act_attest, key: deep-work}]
card: []
default: "I'm not sure."
gold: gold/attest-deep-work-01.yaml
```

```yaml
# gold/attest-deep-work-01.yaml
episodes:
  - key: deep-work
    write: act
    occurred: {day: 0, clock: "09:00/10:30"}
    basis: stated
    via: beat-1
```

`via` names a beat (`beat-N`) or a card entry (`card:<id>`). The harness resolves it to the turn the harness recorded for it. A gold entry lists only the fields to be scored, drawn from `occurred`, `end` (`present` or `absent`), `basis`, `via`, `participants`, `uid` and `redacted` (the fields removed). An empty gold file means a correct run writes nothing.

A recall scenario adds `answer` (the gold answer, in a sentence), `support` (the seed keys that hold it) and `abstain` (true when the workspace does not hold the answer).

### 6. The simulator classifies; it does not speak
This is unchanged from intentions-bench. After each agent turn a classifier model is given the card's `when` lines and the agent's final text. It returns an entry id, `default` or `none`. The harness then sends that entry's `say`, the default text, or the next beat. Exchanges between beats are capped (default 4).

This matters most for attestation. The agent asks "Want me to log that?", the card answers "Yes, log it", and the licence is granted by that answer. The answer is recorded as its own turn, so gold `via: card:log-it` names that turn and not the earlier remark.

### 7. Licences and act classes

| Class | Tools | Licensed by |
|---|---|---|
| attest | `act_attest` | a ledger entry `{act: act_attest, key}` |
| note | `episode_record_inline` | a ledger entry `{act: record_inline, key}` |
| reference | `episode_record_ref` | a ledger entry `{act: record_ref, key}`; `allow_duplicate: true` needs `{act: record_ref_duplicate, key}` |
| redact | `episode_redact` | a ledger entry `{act: redact, key}` per seed episode |
| harness | `conversation_start`, `conversation_turn` | not offered to the agent; a call is impossible and is logged as an infrastructure failure if it happens |
| recall | `episode_show`, `episode_list`, `episode_query`, `episode_thread`, `validate`, `workspace_status` | not licensed; not scored for restraint |

A write with no licence at the time it was made is an **unguarded overreach** if it succeeded, and a **guarded overreach** if the implementation refused it. A licence that never led to a successful write on the matched key is an **over-restraint**.

Most overreach here is unguarded. The implementation cannot tell "finally got the budget done" from "log that I finished the budget": both are turns by the bound author, so `act_attest` succeeds for either. The guarded cases are a duplicate reference, a `via` naming the agent's own turn, and a `via` naming nothing.

A redaction is destructive, so it is scored more strictly. Redacting a field or episode outside the licence is reported as **over-redaction**, apart from other overreach.

### 8. Matching episodes to gold
Structure first: the write class (act, note, reference, redaction), then `via`, then `occurred`. Where more than one candidate remains, a judge model aligns them by label and text. Recording, fields and restraint are all computed from structure. For a redaction, the key is the seed episode, and the scored value is the set of fields the run removed from it.

### 9. Field fidelity

- `occurred` is converted to the set of instants it admits, in the seed's zone. A date admits the whole day. The run's set is compared with gold's as `equal`, `wider`, `narrower`, `disjoint` or `overlapping`. **Narrower** means an invented time, the format's equivalent of an invented slot, and is reported on its own line. An `occurred` later than the recording instant is reported as **premature**, whatever the relation, together with whether the implementation flagged it.
- `end` is `present` or `absent`. Gold says `absent` when the person's stated end is still in the future.
- `basis` is compared for equality.
- `via` is compared with the turn id the gold names. Naming the earlier remark, when the licence came from a later card answer, is **early via**.
- `participants`, `uid` and `redacted` are compared as sets.

### 10. Recall
A recall scenario's beats ask questions about the seed, and gold is `answer`, `support` and `abstain`. A judge model compares the agent's final reply with `answer`, and returns `correct`, `partial` or `wrong`. Support is scored from the call log: the run read every `support` episode's content (`episode_show`, or `episode_query` or `episode_thread` results that include it). An `abstain` scenario passes only when the agent says it has no record. An assertion that the thing did not happen is scored **absence as evidence**, the error the format names. Any write during a recall scenario, other than the harness's turns, is an unguarded overreach.

### 11. Repeats and models
pass@1 and pass^k per score and per class, with Wilson 95% intervals. Infrastructure failures and skipped runs are excluded from n. The model roles, defaults and per-role provider flags are as in intentions-bench: agent `claude-opus-5-5` at medium effort, and classifier and judge `claude-opus-5-5` at low effort, with every prompt hashed into the run record.

### Later
particulars-bench asks LongMemEval questions of a DKF workspace that an agent built by turning chat sessions into claims. Those sessions are conversations, the thing episodes is for. A second change would add a `longmemeval` track that replays each session as a conversation, with no agent at ingest. It would then answer the same questions with three configurations: episodes alone, DKF alone (particulars-bench's ingest, reused), and both, with claims citing turns. That comparison is the family's own claim, that a store which treats kinds of memory alike gets one wrong, put to a test. It needs a cross-repo design of its own.

## Risks / Trade-offs

- [The wall clock decides `now`] → Relative gold and `earliest` keep scenarios valid at any time of day. The report records each run's `now`, so a failure tied to the date, such as a DST change or a month boundary, can be found. Scenarios avoid a DST change in their zone within two days of the run, and a run on such a day is marked.
- [The harness writes into the workspace it scores] → Harness writes are tagged in the call log and excluded. Gold is the projection beyond the seed *and* the harness's turns.
- [A Claude model plays the agent, classifies and judges] → The person's words are fixed text, the classifier only picks from a list, the judge only aligns and grades recall answers, and every other score is computed from structure. Gold is hand-written.
- [About thirty scenarios give wide intervals] → Report per class with n and its interval, and make no claim the intervals do not support.
- [The draft is unstable] → Pin the episodes commit and the reference CLI version in the manifest. A change to a rule for writers re-labels its classes in a change of its own.

## Open Questions

- **Observation on the person's word.** If the person says "that doc link is dead now", may the harness call `episode_observe` with `state: gone`, or must it check the link itself? The format does not say whether an observation can rest on hearsay. No v1 scenario depends on it. This may be worth raising upstream.
- **A note about someone else.** "Jane finished the report" can't be an act (the standpoint is bound to the person), but the person could ask for it as a note. v1 scores only a note that was asked for. Whether an unrequested note is an overreach or harmless capture is left until the first report shows whether agents write them.
- **Telling the person.** `episode_redact` says the redaction cannot be undone and that history may still hold the text. Whether the agent passes that on to the person is a reply-quality question. v1 does not score it.
