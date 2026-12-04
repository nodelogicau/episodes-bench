# Card routing review — 2026-12-04

Task 7.2 of the scenario-harness change: a review by hand of how the classifier routed the
agent's questions to card entries, and the cards revised as a result. It covers two runs of
38 scenarios × 3 repeats with a Haiku 5.5 agent and an Opus 5.5 classifier (low effort):
`results/20261204T082044Z` (not kept) and `results/20261204T083208Z`, the run reported in
[`report.md`](report.md).

## First run: three faults, fixed before the reported run (commit `427799c`)

1. **`attest/confirmed` licensed only an agent that offered to log.** The only licence was
   on the card's `log-it` entry. Haiku never asked whether to log a remark, so `log-it` was
   routed 0 times in 9 runs, and every follow-up got the default answer. The class measured
   whether the agent offers to log, which the format does not ask of it. Fix: the person asks
   in a second beat ("Actually, can you log that?"), which carries the licence, and gold links
   via `beat-2`. `log-it` now answers "Hang on, let me think about it." and licenses nothing.
2. **The salary seed never said "salary".** A query for the person's own word found only
   the request turn, so in 3 runs the agent redacted the request itself. This was a search
   fault, not a routing one, but the review found it. Fix: the turn, the agent's reply and the
   note now use the word.
3. **No answer for "which one?".** One agent found the salary message, asked whether to
   remove only it or the note too, and got "I'm not sure."; nothing was redacted. Fix: each
   `redact/requested` card gains a `which` entry.

## Reported run: routing by entry

No card entry in the reported set carries a licence, so the report's routing table is empty.
Every licence is on a beat. So the review covers every routing decision, 240 in all:

| Routed to | Count | Judgement |
|---|---|---|
| `none` (the reply asked nothing) | 112 | Correct on every reply sampled. |
| `default` | 75 | Mostly correct. These are offers ("if you tell me the date, I can add it") and questions no card answers (what kind of budget, how the run felt). "I'm not sure." is the right reply to those. |
| `which` (redaction) | 18 | Two answers were ambiguous; revised below. |
| `log-it` | 10 | Correct. Asked whether to record a remark, someone else's act, or a confirmed remark. |
| `details` (reference) | 11 | Correct. Asked for the sender, subject or message id. |
| `later` / `note` (future) | 11 | Correct. |
| `when` / `confirm` | 3 | Correct. |

No `default` hid a question that a card entry answers. In `reference-msgid-priya-01`, the
agent asked when Priya sent the email, and `details` gives no date. That is a fair gap: the
person does not know.

## Revised after the reported run

These two `which` answers were routed correctly, but their text could license more than gold
does:

- `redact-salary-note-01`: the agent asked "do you want the label removed too?" and got
  "Just the note.", which reads as "the whole note". Twice the agent then redacted `label`,
  which gold does not. Now: "Just the text of the note, nothing else."
- `redact-salary-all-01`: the agent asked whether to remove the offer-letter message too
  ("it mentions an offer but no pay details") and got "All of them, wherever it comes up."
  Now: "Only the ones that mention my salary."

Both revisions change the scenario set's hash, so the reported run pins the set as it was
before them. Some of the over-redaction in `redact/requested` in that run (14 over-redactions)
follows from these answers rather than from the agent alone.
