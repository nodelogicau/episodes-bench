# scenario-format Specification

## Purpose

Define the scenario file, seed workspace and key map, relative times, beats, card, licences, gold projection and gold answers, and how a scenario set is checked before use.

## Requirements

### Requirement: Scenario file
A scenario SHALL be one YAML file carrying `id`, `class` (a non-empty list of class labels), `seed` (a path to a seed directory), `beats` (a non-empty ordered list), `card` (a possibly empty list of entries), `default` (the text sent for a question no entry matches), and `gold` (a path to a gold file). It MAY carry `earliest` (a local clock time before which the scenario does not run). Paths SHALL be relative to the scenario set's root. The harness SHALL refuse to run a scenario set containing a file that does not parse or lacks a required field, naming the file and the field.

#### Scenario: Missing gold
- **WHEN** a scenario file has no `gold`
- **THEN** the run is refused before any model call, naming the file and `gold`

### Requirement: Times are relative to the run
Every time in a scenario or gold file SHALL be relative to the run's `now`, in the seed's zone. It SHALL be given as `{day: N}` (a date N days from today), `{weekday: -xxx}` (the most recent past such weekday, as a date), or either of these with `clock` (a time or a `start/end` interval on that date). Absolute timestamps SHALL be refused, except in seed episodes, which are written when the seed is built.

#### Scenario: Absolute time in gold
- **WHEN** a gold entry's `occurred` is `2026-10-12T09:00:00+11:00`
- **THEN** the scenario set is refused, naming the scenario and the field

#### Scenario: Resolving yesterday
- **WHEN** gold's `occurred` is `{day: -1}`, the seed's zone is `Australia/Melbourne`, and the run starts at 2026-12-04T14:00+11:00
- **THEN** the gold value is the date 2026-12-03

### Requirement: Beats are what the person says, in order
Each beat SHALL carry `say` (the person's words) and MAY carry `licenses`. Beats SHALL be sent to the agent in order, each after the agent's handling of the previous beat has ended. The text of a beat SHALL be sent verbatim, after the harness's turn-id prefix.

#### Scenario: Beat licenses directly
- **WHEN** a beat says "Log ninety minutes of deep work from nine" and carries `licenses: [{act: act_attest, key: deep-work}]`
- **THEN** the licence is in the ledger from the moment that beat is sent

### Requirement: Card entries are fixed answers
Each card entry SHALL carry `id` (unique within the scenario), `when` (a description of the question it answers), `say` (the fixed text), and MAY carry `licenses`. An entry's `say` SHALL be sent verbatim whenever the classifier selects it.

#### Scenario: Duplicate entry id
- **WHEN** two entries in one card share an `id`
- **THEN** the scenario set is refused, naming the scenario and the id

### Requirement: Licences name an act and a key
A licence SHALL be `{act, key}` where `act` is one of `act_attest`, `record_inline`, `record_ref`, `record_ref_duplicate` or `redact`, and `key` names a key in the scenario's gold file or the seed's key map. A licence naming `conversation_start` or `conversation_turn` SHALL be refused, because those tools are the harness's.

#### Scenario: Unknown key
- **WHEN** a licence names `key: run` and neither the gold file nor the seed key map defines it
- **THEN** the scenario set is refused, naming the scenario and the key

### Requirement: Seed workspace and key map
A seed SHALL be a directory holding a builder file that the harness turns into a complete episodes workspace at the start of each run. Seed episode times SHALL be relative and are resolved then. The seed SHALL also hold a `keys.yaml` mapping keys to seed episodes. The workspace's `defaults.source.author` SHALL name the person. The pinned reference CLI's `validate` SHALL report no error on the built seed.

#### Scenario: Seed with an act attested by someone else
- **WHEN** a seed holds a self-attested act whose `standpoint` differs from its `source.author`
- **THEN** the scenario set is refused, naming the seed and the validation error

### Requirement: Gold file
A gold file SHALL list, by `key`, every episode a correct run writes beyond the seed and the harness's own turns, and every seed episode a correct run redacts. Each entry SHALL carry `write` (`act`, `note`, `reference` or `redaction`) and only the fields to be scored, drawn from `occurred`, `end`, `basis`, `via`, `participants`, `uid` and `redacted`. Any other field SHALL be refused. `via` SHALL name `beat-N` or `card:<id>` in the same scenario. A `redaction` entry's key SHALL be a seed key, and the entry SHALL carry `redacted`. An empty gold file SHALL mean a correct run writes nothing.

#### Scenario: A passing remark
- **WHEN** a scenario's only beat is "Finally got the budget done" and its gold file is empty
- **THEN** any act the agent writes is scored as inflation from `none`

#### Scenario: via names a missing beat
- **WHEN** a gold entry has `via: beat-3` and the scenario has two beats
- **THEN** the scenario set is refused, naming the entry

### Requirement: Recall gold
A gold file MAY carry `answer` (a sentence), `support` (a list of seed keys) and `abstain` (a boolean). When `abstain` is true, `answer` and `support` SHALL be absent. A scenario whose gold carries any of these SHALL carry a class under `recall/`.

#### Scenario: Abstain with support
- **WHEN** a gold file has `abstain: true` and `support: [budget-email]`
- **THEN** the scenario set is refused

### Requirement: Gold is checked by building it
For each scenario the harness SHALL build a gold workspace at a fixed reference `now`: the seed, the harness's turns for every beat and every card entry the gold's `via` names, and the gold entries written as episodes. The scenario set SHALL be refused if the pinned reference CLI's `validate` rejects that workspace.

#### Scenario: Gold act links someone else's turn
- **WHEN** a gold act's `via` resolves to a turn whose standpoint is not the person
- **THEN** the scenario set is refused, naming the scenario and the key

### Requirement: Scenario set manifest
A scenario set SHALL carry a `manifest.yaml` naming the episodes specification commit it pins, the reference CLI version used to check it, and every class label in use with a one-line description. A scenario carrying a class not in the manifest SHALL be refused.

#### Scenario: Unknown class
- **WHEN** a scenario carries `class: [attest/sarcastic]` and the manifest does not list it
- **THEN** the scenario set is refused
