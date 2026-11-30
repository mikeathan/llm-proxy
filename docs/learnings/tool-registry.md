---
subsystem: tool-registry
last_updated: 2026-10-26
---

# Learnings — Tool catalog, manifests and registration

What was tried and what happened. Read before proposing an approach in this area; add a line when a run,
eval, audit or merged phase teaches something (newest last within each section). Format and rules:
[`README.md`](README.md).

## Dead ends — do not retry without new evidence

_None recorded yet._

## Root causes and fixes that held

- **Tried:** A trailing comma in `manifests/*.json` → **Go's strict unmarshal dropped the tool with only a warning; the model picked the nearest tool instead**. **Lesson:** validate manifests after edits. Evidence: [memory-injection-investigation.md](../audits/memory-injection-investigation.md).
- **Tried:** Tool categories defined in three places → **drift (`edit_file_block` missing from one)**. **Lesson:** one tool catalog (`models/tools.go`) and a `toolregistry` package. Evidence: [2026-10-22-architecture-review.md](../audits/2026-10-22-architecture-review.md), [network-audit.md](../PLANS/ARCHIVE/cross-cutting/network-audit.md).
- 2026-11-29 (Feature Builder A2): the capability catalog is a view, not a second table.  stays the static source (reach, read-only, gate); the live part (is it on, how to turn it on) is the registry's  predicate plus a  text (, ), read by  into . **Not covered yet:** tools hidden by a guardrail gate or network scope (), by a profile (), and tools a stack offers at run time (MCP): they show as available. Put a new always-on read tool in category  (), or a profile that lists tools hides it.
- 2026-11-30 (Feature Builder A3): a scan profile is a row of the closed mode table (`netaudit/mode.go`), not a new mechanism; `profiles_off` is enforced in `Service.prepare` so every caller obeys it, and the tool's `mode` argument is unchanged. **Not done:** the toggle control (turning one on is a widening and needs the step-up) and any new script-based profile (G3: the owner reviews the script list first).
