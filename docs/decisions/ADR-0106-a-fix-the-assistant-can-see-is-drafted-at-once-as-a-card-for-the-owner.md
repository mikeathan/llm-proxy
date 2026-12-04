---
id: ADR-0106
title: A fix the assistant can see is drafted at once as a card for the owner to review
status: proposed
date: 2026-12-04
subsystems: [mcp]
supersedes:
superseded_by:
---

# ADR-0106: A fix the assistant can see is drafted at once as a card for the owner to review

## Context
"list all movies on jellyfin" on vertex (conv_20261204105618, v0.163.0) got a cut answer (1 of 117 items) and a note with `pick_examples`. The
model named the exact fix and then asked "Want me to draft it?" in text. The owner expected a dialog, a card saying what would be added and
where, and read the sentence as no offer at all. v0.163.0 had kept ADR-0102's rule "draft only on a yes", which came from a 2026-12-03
chat where a model drafted a source card nobody asked for (primed by an earlier "draft a read" turn).

## Decision
When what the owner saved cannot answer (a source answer cut to fit the chat, no read that answers, a saved item `check_setup` shows as not ok),
the model says in one line why and calls the draft tool in the same reply (`propose_source`, `propose_panel`). The draft is a card the owner
reviews, tests and saves; nothing is saved or read until they do (ADR-0098), so a yes first adds a step without protecting anything.

The wording is one constant, `stacksdk.DraftFixRule`, used by the cut-answer notes (`sources/fit.go`), the missing-read advice
(`sources/sources.go`), the `propose_source` description and the `check_setup` description. Tests keep every one of them on it.

The guard stays in the same constant: a question a saved read already answers gets its answer, not a draft, and a draft is never a way around
the source (the notes still forbid fetching the address another way).

## Consequences
- This reverses the 2026-12-03 owner decision recorded in ADR-0102 ("no draft card the owner did not ask for; drafting at once was built and
  removed") for the cases above only; asking for a source or a read, and plain questions, behave as before.
- Risk: a model that drafts when a saved read would have answered. The rule's last sentence and the tool description are the only brake; it is
  model behaviour, so the vertex check below is the real test.
- A dismissed card costs the owner one click; nothing was saved.

## Amendment 2026-12-04 (v0.164.0): vertex showed the sentence is not enough, so a cut read gets a fixed step
The check ran on vertex with v0.163.2 deployed (the note carried `DraftFixRule`): the local Qwen3.6 answered with a table of 27 of 99 films and
asked in a sentence; deepseek-v4.1-flash listed the rows as the answer; glm-5.3-flash had not answered after four minutes. None called
`propose_source`. A table of rows reads as an answer, and one sentence at the end of a long note loses to it. This is the fallback the
alternatives named, built as a fixed step and not a model pick: the stack records which saved read's last chat call was too large
(`sources.StateNeedsPicks`, `StateTooBig`), reports it as `ServicePart.Cut` (`models.StepService.Cut`), and `nextsteps.cutSteps` writes one chip per
source from two saved names: "Redraft my <source> source's <read> read so it picks only the values my last question needs." No remote text and no
`pick_examples` reach the chip. It is offered only when the read was made in that chat, `propose_source` is offered and did not run (a model
that drafted gets no second offer), and it replaces the picked `source_new_read` for that chat. It stays when the model's pick call fails. The
rule in the notes stays: a model that drafts at once still saves the owner a click. The same check showed a panel draft failing on a path with
`data[0]` dropped and the model then blaming the format; a failed piece now lists up to five paths from the answer's own keys
that end like the wrong path (`pick.Similar`); none when no key does, so a sensor that is silent on purpose is not pointed at another value.

## Alternatives considered
- **A button the owner presses to ask for the draft** (a chip from ADR-0095). Keeps the old rule and is generic, but is a second step for
  something that is already only a proposal. Fallback if drafting at once proves noisy.
- **Keep asking in text.** What v0.163.0 did; the owner did not see an offer.

## Links
ADR-0098, ADR-0102 (amended), ADR-0105 (amended), `stacks/sdk/ports.go` (`DraftFixRule`), `docs/learnings/mcp.md` (2026-12-04).
