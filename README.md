# episodes-bench

Benchmarks for implementations of the [Episodes Format](https://github.com/nodelogicau/episodes).

> **Status: proposed.** The first change, the scenario harness, is in
> [`openspec/changes/scenario-harness/`](openspec/changes/scenario-harness/).

Like [particulars-bench](https://github.com/nodelogicau/particulars-bench) and
[intentions-bench](https://github.com/nodelogicau/intentions-bench), this measures a
system: an agent, taught only by what an implementation's MCP server says, using only
the tools that server offers. It scores the judgement the format leaves to a writer:
when to attest an act, how to time it, what to link it `via`, what to redact, and how
to recall what happened without treating an absent episode as evidence.
