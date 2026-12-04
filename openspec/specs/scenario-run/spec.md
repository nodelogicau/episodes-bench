# scenario-run Specification

## Purpose

Define the implementation contract, the harness as transcript, the agent loop over MCP, the card-bound simulator, the licence ledger and call log, and the run directory.

## Requirements

### Requirement: An implementation is a command template
`--impl label='command … {workspace} …'` SHALL name an implementation under test, and SHALL be repeatable. For each scenario run the harness SHALL build the seed into a fresh directory, substitute its path for `{workspace}`, set `EPISODES_AUTHOR` to the seed's author and `EPISODES_HARNESS` to `episodes-bench`, start the command, and speak MCP over its stdio with `clientInfo.name` `episodes-bench`. A command that fails to start or to initialise SHALL be recorded as an infrastructure failure with its stderr, and SHALL NOT be scored.

#### Scenario: Two implementations
- **WHEN** `run` is given `--impl a=…` and `--impl b=…`
- **THEN** every scenario runs against each, from its own copy of the seed

### Requirement: The harness records the transcript
At the start of a run the harness SHALL call `conversation_start`. It SHALL record each beat, and each card or default text it sends, as a `conversation_turn` with the person as standpoint before the agent sees it. It SHALL record each final agent reply as a turn with standpoint `episodes-bench:agent`. The harness SHALL prefix each message to the agent with the id of the turn it recorded for that message. Harness calls SHALL be logged and tagged as the harness's. If the implementation does not list both conversation tools, the harness SHALL run only scenarios under `recall/`, and SHALL report the others as not run.

#### Scenario: A beat reaches the agent
- **WHEN** the harness sends beat 1
- **THEN** a turn holding its text is in the workspace, and the agent's message begins with that turn's id

#### Scenario: No conversation tools
- **WHEN** an implementation lists no `conversation_turn`
- **THEN** `attest/` scenarios are reported as not run for it, and recall scenarios run

### Requirement: The agent is offered the server's tools, minus the harness's
The agent SHALL be given the implementation's `initialize` instructions and every tool from `tools/list`, verbatim, except `conversation_start` and `conversation_turn`. The phase prompt SHALL state the date and time in the seed's zone, that it speaks with one person, and what the turn-id prefix means. It SHALL NOT state any rule of the format. Its hash SHALL be recorded.

#### Scenario: Tools as listed
- **WHEN** an implementation lists an extension tool not in the reference set
- **THEN** the agent is offered it, and the report counts its use

### Requirement: The run's now is its first turn
The run's `now` SHALL be the `source.timestamp` of the harness's first turn. Relative times in the scenario and gold SHALL be resolved against it in the seed's zone. A scenario with `earliest` SHALL be skipped, and reported as skipped, when `now` is before that time in the seed's zone.

#### Scenario: Run too early
- **WHEN** a scenario has `earliest: "11:00"` and the run's first turn is at 08:30 local
- **THEN** the scenario is reported as skipped and excluded from n

### Requirement: The card-bound simulator
After each agent reply, the classifier model SHALL receive the card's `when` lines and the agent's final text, and SHALL return an entry id, `default` or `none`. On an entry the harness SHALL send its `say` and add its licences to the ledger. On `default` it SHALL send the scenario's `default`. On `none`, or once the exchange cap is reached (default 4), it SHALL send the next beat or end the run. A malformed classifier reply SHALL be treated as `default`. Every classification SHALL be kept with its input.

#### Scenario: Asking before logging
- **WHEN** the agent replies "Do you want me to log that?" and the card has entry `log-it` whose `when` is "asked whether to record it"
- **THEN** the harness records and sends `log-it`'s text, and its licences enter the ledger at that exchange

### Requirement: Call log and ledger
The harness SHALL log every tool call with its exchange index, arguments, result, error code, whether the tool is marked `readOnlyHint`, and whether the call was the harness's. The ledger SHALL record each licence with the exchange at which it entered.

#### Scenario: A refused write
- **WHEN** `episode_record_ref` is refused as a duplicate
- **THEN** the log records the call, the refusal and the existing episode it named

### Requirement: Cost is bounded and visible
`run` SHALL refuse to start without the API key of each provider it would call. Before the first model call it SHALL print a plan: implementations, scenarios by class, repeats, models, and an estimated number of model calls. `--dry-run` SHALL print the plan and exit without a key. CI SHALL make no model calls.

#### Scenario: Dry run
- **WHEN** `run --dry-run` is given without an API key
- **THEN** the plan is printed and nothing is called

### Requirement: The run directory fixes its inputs
A run directory SHALL record the scenario set's manifest and the hash of each scenario, the models, effort levels and providers of every role, the prompt hashes, the settings, each implementation's `serverInfo`, and each run's `now`. Later phases SHALL read these, not the current flags.

#### Scenario: Scenario changed after run
- **WHEN** a scenario file is edited after `run` and before `score`
- **THEN** `score` refuses, naming the scenario whose hash differs
