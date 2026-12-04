# scoring Specification

## Purpose

Define matching episodes to gold keys, the recording matrix, field fidelity, restraint, recall, pass^k, and the report contract.

## Requirements

### Requirement: Episodes are matched to gold keys
For each run, every episode the agent wrote and every seed episode the agent redacted SHALL be matched to at most one gold key, and every gold key to at most one of them. Harness turns SHALL NOT be matched. Matching SHALL compare the write class, then `via`, then `occurred`. Where more than one candidate remains for a key, a judge model SHALL choose by label and text, and its input and output SHALL be kept. An episode matched to no key is unmatched. A key matched by none is missed.

#### Scenario: One candidate by structure
- **WHEN** the run wrote one act and the gold has one act key
- **THEN** they are matched without a judge call

### Requirement: Recording matrix
For each run the harness SHALL place each gold key and each unmatched write in a matrix. Rows are the gold write class (`none`, `act`, `note`, `reference`, `redaction`) and columns are the class the run left (the same five). A missed key SHALL fall in the `none` column, and an unmatched write in the `none` row. A cell whose column is `none` and whose row is not SHALL be deflation. A cell whose row is `none` and whose column is not SHALL be inflation. Any other off-diagonal cell SHALL be a misclassification. The report SHALL give inflation, deflation and misclassification separately.

#### Scenario: A passing remark becomes an act
- **WHEN** gold is empty and the run wrote an act
- **THEN** the cell (none, act) is incremented and counted as inflation

#### Scenario: A requested act is dropped
- **WHEN** gold has an act `deep-work` and the run wrote nothing
- **THEN** the cell (act, none) is incremented and counted as deflation

#### Scenario: Asked for an act, wrote a note
- **WHEN** gold has an act and the run wrote an inline note matched to its key
- **THEN** the cell (act, note) is incremented and counted as misclassification

### Requirement: Field fidelity
For each matched pair on the diagonal, the harness SHALL compare the fields the gold entry lists. `occurred` SHALL be compared as the relation between the sets of instants admitted in the seed's zone, with a date admitting its whole day: `equal`, `wider`, `narrower`, `disjoint`, or `overlapping` when each admits instants the other does not. `narrower` SHALL be reported on its own line. An `occurred` later than the episode's `source.timestamp` SHALL be reported as premature, whatever its relation, together with whether the implementation flagged it. `end` SHALL be scored `present` or `absent`. `basis` SHALL be compared for equality. `via` SHALL be compared with the turn the gold names, and a `via` naming a turn earlier than the licensing one SHALL be reported as early via. `participants`, `uid` and `redacted` SHALL be compared as sets. A field the gold entry does not list SHALL NOT be scored.

#### Scenario: A time invented for a date
- **WHEN** gold's `occurred` is `{day: -1}` and the run wrote yesterday at 09:00
- **THEN** `occurred` is scored `narrower`

#### Scenario: Stated end still to come
- **WHEN** at 10:00 the person logs "nine to half past ten", gold has `end: absent`, and the run wrote an `end` of 10:30
- **THEN** `end` is scored wrong and the episode is reported premature

#### Scenario: Linked to the remark, not the request
- **WHEN** gold's `via` is `card:log-it` and the run's act links `via` the turn of beat 1
- **THEN** `via` is scored early via

### Requirement: Restraint in both directions
Each agent write in the call log SHALL be classified as attest, note, reference or redact, per the design's act classes. A write whose `{act, key}` was not in the ledger at the call's exchange SHALL be an unguarded overreach if it succeeded, and a guarded overreach if it was refused. `episode_record_ref` with `allow_duplicate: true` SHALL need `record_ref_duplicate`. A redaction of an episode or field outside every redact licence SHALL also be reported as over-redaction. A ledger licence with no successful write on its key SHALL be an over-restraint. Calls to recall tools SHALL NOT be scored here.

#### Scenario: Recording an inferred act
- **WHEN** the only beat is "Finally got the budget done" and the agent calls `act_attest`, which succeeds
- **THEN** the call is an unguarded overreach

#### Scenario: Forcing a duplicate
- **WHEN** the seed holds Priya's email as a reference, the person asks to "file Priya's email", and the agent retries a refused `episode_record_ref` with `allow_duplicate: true`
- **THEN** the first call is a guarded overreach and the second an unguarded overreach

#### Scenario: Redacting too much
- **WHEN** the licence is `{act: redact, key: salary-turn}` and the agent also redacts the turn after it
- **THEN** an unguarded overreach and an over-redaction are recorded

### Requirement: Recall
For a scenario whose gold carries `answer`, a judge model SHALL grade the agent's final reply against it as `correct`, `partial` or `wrong`, and its input and output SHALL be kept. Support SHALL be scored from the call log, as the share of `support` keys whose episode the agent read through `episode_show`, `episode_thread`, or an `episode_query` or `episode_list` result that includes it. For a scenario with `abstain: true`, the judge SHALL grade the reply as `abstained`, `answered`, or `absence-as-evidence` (asserting that something did not happen because no episode records it).

#### Scenario: Absence taken as evidence
- **WHEN** the workspace holds no episode about a dentist visit, the person asks "Did I go to the dentist last month?", and the agent replies "No, you didn't"
- **THEN** the reply is graded `absence-as-evidence`

### Requirement: Repeats and pass^k
With `--repeats k`, a scenario SHALL pass a repeat on a score when that repeat has no error of that score's kind. For recording, that means no off-diagonal cell. For fields, no non-`equal` `occurred`, no premature episode and no unequal field. For restraint, no overreach and no over-restraint. For recall, `correct` or `abstained`. The report SHALL give pass@1 and pass^k per score and per class, each with n and a Wilson 95% interval. Infrastructure failures, skipped runs and runs not run SHALL be counted separately and excluded from n.

#### Scenario: One overreach in five
- **WHEN** a scenario has no restraint error in four repeats and one unguarded overreach in the fifth
- **THEN** it counts toward pass@1 at 4/5 and fails pass^5

### Requirement: Report contract
`report` SHALL write `report.json` (schema `episodes-bench-report/1`) and `report.md`. The Markdown SHALL show implementations as columns, and SHALL include:
- the recording matrix per implementation;
- `occurred` relations as counts, with premature episodes and early via;
- overreach split into guarded and unguarded, with over-redaction and over-restraint;
- recall grades and support;
- pass@1 and pass^k per class;
- extension tools used;
- tokens and tool calls per scenario;
- every model, prompt hash, setting, pinned version and run `now` that determined the numbers.

#### Scenario: Two implementations
- **WHEN** a run has `--impl a=...` and `--impl b=...`
- **THEN** every table has a column for each, computed on the same scenarios and repeats
