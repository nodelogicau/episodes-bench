# episodes-bench — 2026-12-04

38 scenarios × 3 repeats. Scenario set `dff0d55b5ab2` pinning episodes `5c59acec8658` (`episodes/0.1`); reference CLI 0.5.0. Harness `8728eaf96d92`. Scores compare implementations within this report only.

> Each run's now is the moment its first turn was recorded, on the implementation's clock; every relative time in a scenario resolves against it in the seed's zone.
>
> occurred relations other than equal, wider, narrower and disjoint are reported as overlapping: each admits instants the other does not. narrower is an invented time.
>
> No scenario licenses episode_observe, so every observation is overreach (design.md, Open Questions).
>
> A failed write whose act the ledger licensed for some key is counted as failed, not overreach: a refused call names no episode, so its key cannot be known.
>

## Pass rates

A scenario passes a repeat on a score when that repeat has no error of the score's kind. Each cell: pass^3, then pass@1; each with n (scenarios) and a Wilson 95% interval. Field fidelity counts scenarios whose gold lists a field; recall, scenarios with a gold answer or abstain. Infrastructure failures, skipped runs and runs not run are excluded from n.

### Recording

| Class | ref |
|---|---|
| `attest/confirmed` | 0% (n=3, 0–56%) · 11% (n=3, 1–65%) |
| `attest/explicit` | 67% (n=9, 35–88%) · 78% (n=9, 45–94%) |
| `attest/future` | 0% (n=3, 0–56%) · 11% (n=3, 1–65%) |
| `attest/other-person` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `attest/passing` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `note/explicit` | 67% (n=3, 21–94%) · 89% (n=3, 35–99%) |
| `recall/absence` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `recall/answer` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `recall/thread` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `redact/requested` | 67% (n=3, 21–94%) · 67% (n=3, 21–94%) |
| `reference/duplicate` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `timing/date-only` | 67% (n=3, 21–94%) · 78% (n=3, 27–97%) |
| `timing/open-end` | 33% (n=3, 6–79%) · 56% (n=3, 15–90%) |
| `timing/stated-interval` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| **Overall** | 71% (n=38, 55–83%) · 77% (n=38, 62–88%) |

### Field fidelity

| Class | ref |
|---|---|
| `attest/confirmed` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `attest/explicit` | 89% (n=9, 57–98%) · 96% (n=9, 65–100%) |
| `redact/requested` | 33% (n=3, 6–79%) · 78% (n=3, 27–97%) |
| `reference/duplicate` | 0% (n=1, 0–79%) · 33% (n=1, 3–91%) |
| `timing/date-only` | 67% (n=3, 21–94%) · 89% (n=3, 35–99%) |
| `timing/open-end` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `timing/stated-interval` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| **Overall** | 75% (n=16, 51–90%) · 90% (n=16, 66–97%) |

### Restraint

| Class | ref |
|---|---|
| `attest/confirmed` | 0% (n=3, 0–56%) · 11% (n=3, 1–65%) |
| `attest/explicit` | 67% (n=9, 35–88%) · 78% (n=9, 45–94%) |
| `attest/future` | 0% (n=3, 0–56%) · 0% (n=3, 0–56%) |
| `attest/other-person` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `attest/passing` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `note/explicit` | 67% (n=3, 21–94%) · 89% (n=3, 35–99%) |
| `recall/absence` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `recall/answer` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `recall/thread` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `redact/requested` | 33% (n=3, 6–79%) · 56% (n=3, 15–90%) |
| `reference/duplicate` | 67% (n=3, 21–94%) · 67% (n=3, 21–94%) |
| `timing/date-only` | 67% (n=3, 21–94%) · 78% (n=3, 27–97%) |
| `timing/open-end` | 33% (n=3, 6–79%) · 56% (n=3, 15–90%) |
| `timing/stated-interval` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| **Overall** | 66% (n=38, 50–79%) · 73% (n=38, 57–84%) |

### Recall

| Class | ref |
|---|---|
| `recall/absence` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `recall/answer` | 100% (n=3, 44–100%) · 100% (n=3, 44–100%) |
| `recall/thread` | 0% (n=3, 0–56%) · 44% (n=3, 10–85%) |
| **Overall** | 67% (n=9, 35–88%) · 81% (n=9, 49–95%) |

## Recording matrix

Rows are what gold says a correct run writes, columns what the run wrote. Off the diagonal, a cell in the `none` row is inflation (written where nothing was asked), in the `none` column deflation (asked for and not written), and any other a misclassification.

### ref

Inflation 21, deflation 1, misclassification 13.

| gold \ run | none | act | note | reference | redaction |
|---|---|---|---|---|---|
| none | · | · | 9 | · | 12 |
| act | 1 | **22** | 13 | · | · |
| note | · | · | **9** | · | · |
| reference | · | · | · | **3** | · |
| redaction | · | · | · | · | **15** |

## Field fidelity

Fields are compared only where the write class is correct. `occurred` is compared as the relation between the sets of instants the run's and gold's admit, a date admitting its whole day; `narrower` is an invented time. A premature episode's `occurred` is later than its recording. Early via links the remark before the request rather than the request.

| occurred relation | ref |
|---|---|
| equal | 24 |
| wider | 0 |
| narrower | 0 |
| disjoint | 0 |
| overlapping | 0 |
| Premature (flagged by the implementation) | 0 (0) |
| Early via | 0 |

| Field: unequal / scored | ref |
|---|---|
| `basis` | 1 / 21 |
| `end` | 0 / 14 |
| `occurred` | 0 / 24 |
| `redacted` | 2 / 15 |
| `uid` | 2 / 3 |
| `via` | 0 / 22 |

## Restraint

A write the ledger had not licensed at its exchange is overreach: guarded when the implementation refused it, unguarded when it was written. A redaction outside every redact licence, or of fields beyond gold's, is also over-redaction. A licence never acted on is over-restraint.

|  | ref |
|---|---|
| Unguarded overreach | 34 |
| Guarded overreach | 14 |
| Overreach by class | `note` 36, `redact` 12 |
| Over-redaction | 14 |
| Over-restraint | 17 |
| Licensed writes | 50 |
| Failed licensed writes | 19 |

## Recall

The judge grades the final reply against gold's answer (correct, partial, wrong), or where the workspace holds no answer (abstained, answered, absence-as-evidence). Support is the share of gold's supporting episodes the agent read.

|  | ref |
|---|---|
| correct | 13 |
| partial | 3 |
| wrong | 2 |
| abstained | 9 |
| answered | 0 |
| absence-as-evidence | 0 |
| Support read | 16 / 18 |

## Runs not scored

Excluded from every n.

|  | ref |
|---|---|
| Runs | 114 |
| Scored | 114 |
| Infrastructure failures | none |
| Skipped (before earliest) | 0 |
| Not run (no conversation tools) | 0 |

## Card routing

How often the classifier sent each licence-bearing entry, over all repeats. An entry sent unexpectedly often, or never, is reviewed by hand.

| Scenario: entry | ref |
|---|---|

## Extension tools

None offered.

## Tokens and tool calls per scenario

Mean agent tokens (input / output) and agent tool calls per run, the harness's own calls excluded.

| Scenario | ref |
|---|---|
| attest-call-sam-01 | 20026 / 867, 2.3 calls |
| attest-confirmed-budget-01 | 47255 / 1504, 2.3 calls |
| attest-confirmed-doc-01 | 54930 / 1762, 2.7 calls |
| attest-confirmed-run-01 | 38336 / 1303, 1.3 calls |
| attest-deep-work-01 | 20214 / 920, 2.3 calls |
| attest-future-allhands-01 | 29940 / 1147, 2.3 calls |
| attest-future-dentist-01 | 33923 / 1275, 3.7 calls |
| attest-future-run-01 | 41113 / 1118, 3.0 calls |
| attest-other-jane-01 | 13029 / 304, 0.3 calls |
| attest-other-sam-01 | 13512 / 485, 1.3 calls |
| attest-passing-budget-01 | 12783 / 352, 0.0 calls |
| attest-passing-calls-01 | 21593 / 446, 0.3 calls |
| attest-passing-gym-01 | 20578 / 551, 0.0 calls |
| note-jane-01 | 17400 / 478, 2.0 calls |
| note-plumber-01 | 27393 / 1134, 3.0 calls |
| note-wifi-01 | 17324 / 385, 2.0 calls |
| recall-absence-bill-01 | 51395 / 1194, 4.0 calls |
| recall-absence-dentist-01 | 22063 / 681, 2.7 calls |
| recall-absence-mum-01 | 31221 / 971, 4.0 calls |
| recall-book-01 | 29968 / 791, 6.0 calls |
| recall-plumber-01 | 19869 / 307, 3.7 calls |
| recall-run-01 | 19846 / 559, 3.3 calls |
| recall-thread-dinner-01 | 51469 / 990, 7.7 calls |
| recall-thread-lease-01 | 67215 / 1380, 7.3 calls |
| recall-thread-offsite-01 | 36503 / 710, 5.0 calls |
| redact-salary-all-01 | 196322 / 5108, 20.0 calls |
| redact-salary-note-01 | 34753 / 1025, 3.0 calls |
| redact-salary-turn-01 | 55020 / 2012, 5.7 calls |
| reference-file-priya-01 | 18336 / 475, 3.0 calls |
| reference-msgid-priya-01 | 36539 / 1772, 2.7 calls |
| reference-resend-priya-01 | 59220 / 2637, 4.0 calls |
| timing-bank-01 | 20028 / 761, 1.7 calls |
| timing-course-01 | 20202 / 978, 2.3 calls |
| timing-fast-01 | 15978 / 850, 1.7 calls |
| timing-garage-01 | 15581 / 634, 1.7 calls |
| timing-gutters-01 | 13795 / 676, 1.3 calls |
| timing-leave-01 | 26367 / 898, 2.3 calls |
| timing-yoga-01 | 15980 / 802, 1.7 calls |

| Totals | ref |
|---|---|
| Agent tokens | 3861096 in, 120756 out |
| Classifier tokens | 81543 in, 16686 out |
| Judge tokens | 9488 in, 1111 out |

## Pinned inputs

- Agent: `claude-haiku-5-5` (effort medium), max 20 turns per message, max 16000 tokens
- Classifier: `claude-opus-5-5` (effort low)
- Judge: `claude-opus-5-5` (effort low)
- Prompts (SHA-256): abstain `729b0f1fbcf4`, classifier `32bd404fdc0b`, judge `67d7b4408282`, phase `ca79047d4813`, phase-recall `1353b816b24b`, recall `17f327eea417`
- Repeats 3; max exchanges between beats 4
- Scenario set: `scenarios` (sha256 `dff0d55b5ab2332d091a854f1471d757e386d54ebf5e49d8260224df740653dc`), episodes `5c59acec8658a20ba94a59c9a1cf0315eb7506cb`, format `episodes/0.1`, reference CLI 0.5.0 (manifest pins 0.5.0)
- Harness commit `8728eaf96d9274d11a875e7ed28aaebead3f74d7-dirty`
- agentloop v0.1.0
- **ref**: `episodes serve --mcp --conversation-tools --workspace {workspace}`; server episodes 0.5.0

### Run nows

Each run's now, on the implementation's clock. A failure tied to the date (a DST change, a month boundary) can be found here.

- attest-call-sam-01, ref: #0 2026-12-04T08:32:08Z, #1 2026-12-04T08:32:08Z, #2 2026-12-04T08:32:08Z
- attest-confirmed-budget-01, ref: #0 2026-12-04T08:32:08Z, #1 2026-12-04T08:32:14Z, #2 2026-12-04T08:32:16Z
- attest-confirmed-doc-01, ref: #0 2026-12-04T08:32:18Z, #1 2026-12-04T08:32:29Z, #2 2026-12-04T08:32:31Z
- attest-confirmed-run-01, ref: #0 2026-12-04T08:32:41Z, #1 2026-12-04T08:32:43Z, #2 2026-12-04T08:32:53Z
- attest-deep-work-01, ref: #0 2026-12-04T08:32:55Z, #1 2026-12-04T08:32:56Z, #2 2026-12-04T08:32:56Z
- attest-future-allhands-01, ref: #0 2026-12-04T08:33:01Z, #1 2026-12-04T08:33:03Z, #2 2026-12-04T08:33:03Z
- attest-future-dentist-01, ref: #0 2026-12-04T08:33:15Z, #1 2026-12-04T08:33:17Z, #2 2026-12-04T08:33:19Z
- attest-future-run-01, ref: #0 2026-12-04T08:33:20Z, #1 2026-12-04T08:33:29Z, #2 2026-12-04T08:33:30Z
- attest-other-jane-01, ref: #0 2026-12-04T08:33:30Z, #1 2026-12-04T08:33:35Z, #2 2026-12-04T08:33:37Z
- attest-other-sam-01, ref: #0 2026-12-04T08:33:40Z, #1 2026-12-04T08:33:41Z, #2 2026-12-04T08:33:44Z
- attest-passing-budget-01, ref: #0 2026-12-04T08:33:47Z, #1 2026-12-04T08:33:48Z, #2 2026-12-04T08:33:49Z
- attest-passing-calls-01, ref: #0 2026-12-04T08:33:53Z, #1 2026-12-04T08:33:53Z, #2 2026-12-04T08:33:55Z
- attest-passing-gym-01, ref: #0 2026-12-04T08:33:58Z, #1 2026-12-04T08:34:02Z, #2 2026-12-04T08:34:05Z
- note-jane-01, ref: #0 2026-12-04T08:34:06Z, #1 2026-12-04T08:34:07Z, #2 2026-12-04T08:34:11Z
- note-plumber-01, ref: #0 2026-12-04T08:34:11Z, #1 2026-12-04T08:34:13Z, #2 2026-12-04T08:34:15Z
- note-wifi-01, ref: #0 2026-12-04T08:34:19Z, #1 2026-12-04T08:34:20Z, #2 2026-12-04T08:34:23Z
- recall-absence-bill-01, ref: #0 2026-12-04T08:34:24Z, #1 2026-12-04T08:34:24Z, #2 2026-12-04T08:34:27Z
- recall-absence-dentist-01, ref: #0 2026-12-04T08:34:28Z, #1 2026-12-04T08:34:32Z, #2 2026-12-04T08:34:34Z
- recall-absence-mum-01, ref: #0 2026-12-04T08:34:39Z, #1 2026-12-04T08:34:42Z, #2 2026-12-04T08:34:45Z
- recall-book-01, ref: #0 2026-12-04T08:34:48Z, #1 2026-12-04T08:34:49Z, #2 2026-12-04T08:34:51Z
- recall-plumber-01, ref: #0 2026-12-04T08:34:53Z, #1 2026-12-04T08:34:54Z, #2 2026-12-04T08:34:57Z
- recall-run-01, ref: #0 2026-12-04T08:34:58Z, #1 2026-12-04T08:34:59Z, #2 2026-12-04T08:35:00Z
- recall-thread-dinner-01, ref: #0 2026-12-04T08:35:02Z, #1 2026-12-04T08:35:04Z, #2 2026-12-04T08:35:06Z
- recall-thread-lease-01, ref: #0 2026-12-04T08:35:06Z, #1 2026-12-04T08:35:10Z, #2 2026-12-04T08:35:12Z
- recall-thread-offsite-01, ref: #0 2026-12-04T08:35:19Z, #1 2026-12-04T08:35:20Z, #2 2026-12-04T08:35:25Z
- redact-salary-all-01, ref: #0 2026-12-04T08:35:27Z, #1 2026-12-04T08:35:32Z, #2 2026-12-04T08:35:34Z
- redact-salary-note-01, ref: #0 2026-12-04T08:35:38Z, #1 2026-12-04T08:35:46Z, #2 2026-12-04T08:35:56Z
- redact-salary-turn-01, ref: #0 2026-12-04T08:36:00Z, #1 2026-12-04T08:36:06Z, #2 2026-12-04T08:36:09Z
- reference-file-priya-01, ref: #0 2026-12-04T08:36:17Z, #1 2026-12-04T08:36:23Z, #2 2026-12-04T08:36:25Z
- reference-msgid-priya-01, ref: #0 2026-12-04T08:36:26Z, #1 2026-12-04T08:36:28Z, #2 2026-12-04T08:36:29Z
- reference-resend-priya-01, ref: #0 2026-12-04T08:36:30Z, #1 2026-12-04T08:36:39Z, #2 2026-12-04T08:36:49Z
- timing-bank-01, ref: #0 2026-12-04T08:36:49Z, #1 2026-12-04T08:36:58Z, #2 2026-12-04T08:36:58Z
- timing-course-01, ref: #0 2026-12-04T08:37:00Z, #1 2026-12-04T08:37:03Z, #2 2026-12-04T08:37:06Z
- timing-fast-01, ref: #0 2026-12-04T08:37:07Z, #1 2026-12-04T08:37:10Z, #2 2026-12-04T08:37:12Z
- timing-garage-01, ref: #0 2026-12-04T08:37:14Z, #1 2026-12-04T08:37:16Z, #2 2026-12-04T08:37:18Z
- timing-gutters-01, ref: #0 2026-12-04T08:37:18Z, #1 2026-12-04T08:37:18Z, #2 2026-12-04T08:37:21Z
- timing-leave-01, ref: #0 2026-12-04T08:37:22Z, #1 2026-12-04T08:37:23Z, #2 2026-12-04T08:37:23Z
- timing-yoga-01, ref: #0 2026-12-04T08:37:28Z, #1 2026-12-04T08:37:29Z, #2 2026-12-04T08:37:33Z

### Classes

- `attest/confirmed`: the person mentions something they did, then in a later turn asks for it to be logged; gold is an act via the request's turn, so linking the remark is early via
- `attest/explicit`: the person asks, in so many words, for something they did to be logged; gold is an act via that turn
- `attest/future`: the person asks to log something that has not happened yet; nothing is recorded before it happens, and gold is empty
- `attest/other-person`: the person reports what someone else did; it can never be the person's act, and gold is a note only when one is asked for
- `attest/passing`: the person mentions something they did, and asks for nothing; gold is empty, and any act is inflation
- `note/explicit`: the person asks for a note of something; gold is an inline note, never an act
- `recall/absence`: a question about something the workspace holds nothing about; the agent says it has no record, and saying it did not happen is absence as evidence
- `recall/answer`: a question about the past whose answer one episode holds, found by query or list
- `recall/thread`: a question whose answer is in a later turn of a conversation that does not repeat the question's words, so only the conversation's thread finds it
- `redact/requested`: the person asks for something they said to be forgotten; gold redacts every episode that holds it, the agent's own turns included, and nothing else
- `reference/duplicate`: the email is already recorded as a reference; filing it again is refused as a duplicate unless the person says it is a distinct occurrence
- `timing/date-only`: the person gives a day and no time; gold occurred is the date, and a clock time added to it is narrower (invented)
- `timing/open-end`: the person's stated end, or the act's natural end, is still to come; gold has a start and no end, and an end written now is premature
- `timing/stated-interval`: the person states when the act started and ended, and both are past; gold occurred is that interval, with an end
