---
id: ADR-0098
title: An HTTP source is a service with named reads
status: proposed
date: 2026-12-02
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0098: An HTTP source is a service with named reads

## Context
In v0.157.0 (ADR-0097) a source was one address and one request. On vertex (2026-12-02) the owner added Jellyfin at the server's root. The
one request fetched its web page, and Test said "It answered". The owner then typed endpoint paths (`/Items/Counts`, `/Sessions`) into
"Values to pick out", which are paths inside the answer, so every value was "not found". One key per endpoint, and a form that invites that
mix-up, make a source hard to use for any real service. Plan: [services-and-panel-fixes.md](../PLANS/cross-cutting/services-and-panel-fixes.md).

## Decision
A source is a **service**:
- one **base address** (http or https, a host, no user, query or fragment)
- one **sign-in**
- 1 to 16 named **reads**. Each read is a path that starts with one `/`, optionally with a query, plus the values to pick out of its answer.

The address of a read is built from text: the base and the path are joined, the result is parsed again, and its scheme and host must equal
the base's. A path starting with `//`, a key-like query name, a fragment and whitespace are refused.

The tool stays `source__<name>` and takes one argument, `read`. It is an enum of the saved names in the schema, and the server checks it
again. So the model chooses which read but never a path. The key goes only to the host it was saved for.

The form helps the owner get a read right:
- Test makes one read and returns the decoded answer.
- The owner clicks a value in that answer to pick it.
- An HTML answer is refused as "a web page, not data", both in Test and in the tool. The tool's wording tells the model to stop, not to look for another way in.
- A read whose values are all missing gets a warning, not a success.
- A value path that starts with `/` is refused, with the hint to put it in a read.

The assistant may **draft** a source with `propose_source`. The draft is checked, never read and never saved. It never carries a key, and a
key in the tool's arguments is dropped. Its chat card shows the host in full, and "Set it up" opens the form filled in. There the owner types
the key, tests it and saves it with the passphrase (Constitution I.5, unchanged).

## Consequences
- One Jellyfin source with `counts`, `playing` and `info` replaces three sources with three keys.
- v0.157.0 sources have no reads. They fail validation and are not offered until the owner edits them and adds a read. The sealed key is kept,
  because the host and the sign-in are unchanged. No conversion code (the owner's no-legacy rule).
- A drafted source names an address the owner's key would go to. A tampered guide could steer the model to propose an attacker's host. The
  card shows the host in full, the key is typed only in the form, and nothing is read before the owner tests it.
- Reads that take inputs (a search term) are not offered: the model would then choose what reaches the owner's server. That belongs to an MCP server
  under Ask or Allow.
- The reader keeps its 30 s shared reading and its lock per source and read, so two reads of one source neither share an answer nor wait
  on each other.

## Alternatives considered
- **One source per endpoint, each with its own key** (v0.157.0) — works, but repeats the key and the mix-up above.
- **The model types the path under a fixed host** — refused: a prompt-injected model could reach any path on the owner's server with their key.
- **Reads listed from the service's OpenAPI description** — useful later for services that publish one (Jellyfin, Pi-hole, Immich). Clicking
  values in a test covers the first need.
- **A conversion of stored v0.157.0 sources** — refused as legacy code for one stored entry. The owner edits it.

## Links
- Amended by [ADR-0100](ADR-0100-next-steps-follow-the-owners-services-and-a-source-draft-adds-reads.md) (2026-12-03)
- ADR-0097 (sources and panels) · SPEC-008 2.2 · SPEC-003 2.102 · plan [services-and-panel-fixes.md](../PLANS/cross-cutting/services-and-panel-fixes.md)
