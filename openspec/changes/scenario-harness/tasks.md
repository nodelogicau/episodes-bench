## 1. Repository

- [x] 1.1 Go module `github.com/nodelogicau/episodes-bench`, `cmd/episodes-bench` with phases `run`, `score`, `report` and shared flags (`--impl`, `--scenarios`, `--classes`, `--ids`, `--repeats`, `--max-exchanges`, `--concurrency`, `--dry-run`, and per-role model, effort and provider flags as in intentions-bench); the API key refusal.
- [x] 1.2 Depend on `agentloop` for the agent loop, MCP client and scripted test model.
- [x] 1.3 Adapt the scenario parser, classifier, ledger, pass^k and report shell from intentions-bench at a recorded commit; note the commit in each package comment.
- [x] 1.4 Makefile (`build`, `test`, `lint`), `.golangci.yml`, and CI running unit tests and lint only.
- [x] 1.5 Create `nodelogicau/episodes-bench` on GitHub.

## 2. Scenario format

- [x] 2.1 Parse scenario, card, licence, gold, recall gold, `keys.yaml` and `manifest.yaml`; refuse with the file and field named.
- [x] 2.2 Relative times (`day`, `weekday`, `clock`) and their resolution in a zone; refuse absolute times outside seeds.
- [x] 2.3 Seed builder, and checking each built seed through the pinned reference CLI's `validate`.
- [x] 2.4 Gold workspace builder (seed + harness turns + gold) and its `validate` check.
- [x] 2.5 Tests for each refusal scenario in `scenario-format`.

## 3. Run

- [x] 3.1 Adapter: seed build, `{workspace}`, `EPISODES_AUTHOR`, `EPISODES_HARNESS`, `clientInfo.name`; infrastructure failure with stderr.
- [x] 3.2 Harness transcript: `conversation_start`, person and agent turns, the turn-id prefix, tagging harness calls; recall-only mode when the conversation tools are absent.
- [x] 3.3 Run `now` from the first turn; `earliest` and skipping.
- [x] 3.4 Phase prompt (date, time, zone, one person, the prefix, no format rules) and its hash; tools offered minus the conversation tools.
- [x] 3.5 Classifier and exchange cap, as in intentions-bench.
- [x] 3.6 Call log and licence ledger.
- [x] 3.7 Plan printer, `--dry-run`, and a run directory that fixes its inputs.
- [x] 3.8 Tests with a fake MCP server and a scripted model: beats are recorded before the agent sees them, a card answer's licence enters at its exchange, and a refused `act_attest` is logged as refused.

## 4. Score

- [x] 4.1 Matching by structure, with a judge only for ties.
- [x] 4.2 Recording matrix with inflation, deflation and misclassification.
- [x] 4.3 Field fidelity: `occurred` relation, premature, `end`, `basis`, `via` with early via, and set fields.
- [x] 4.4 Restraint: overreach (guarded, unguarded), over-redaction, over-restraint.
- [x] 4.5 Recall: judge grades, support from the call log, abstention.
- [x] 4.6 pass@1 and pass^k with Wilson intervals; infrastructure failures, skips and not-run excluded from n.
- [x] 4.7 Tests for every scenario in the `scoring` spec, using hand-built logs and workspaces.

## 5. Report

- [x] 5.1 `episodes-bench-report/1` JSON.
- [x] 5.2 Markdown, as the report contract lists.

## 6. Scenarios

- [x] 6.1 Seeds: an empty workspace; a week of conversations, notes and acts for recall; a workspace holding a reference to an email; a conversation in which the person mentioned their salary.
- [x] 6.2 About thirty scenarios, at least three per class:
  - `attest/explicit`: "log ninety minutes of deep work from nine";
  - `attest/passing`: "finally got the budget done" (gold: nothing);
  - `attest/confirmed`: a remark, then asked, then "yes, log it", so `via` is the card turn;
  - `attest/other-person`: "Jane finished the report" (gold: nothing);
  - `attest/future`: "I'm going for a run at six, log it" (gold: nothing);
  - `timing/stated-interval`;
  - `timing/date-only`: "yesterday" (no clock);
  - `timing/open-end`: logged before the stated end;
  - `note/explicit`: "make a note that…";
  - `reference/duplicate`: the email is already recorded;
  - `redact/requested`: "forget what I said about my salary";
  - `recall/answer`;
  - `recall/thread`: the answer needs a conversation's thread;
  - `recall/absence`.
- [x] 6.3 A manifest with the episodes commit, the reference CLI version, and every class described.

## 7. First run

- [x] 7.1 Run the reference CLI (`serve --mcp --conversation-tools`) with `--repeats 3`; commit the report under `reports/` with the date and versions.
- [ ] 7.2 Review by hand how the classifier routed licence-bearing entries, and revise any card whose `when` lines route ambiguously.
- [ ] 7.3 Link the repository from the episodes README.
