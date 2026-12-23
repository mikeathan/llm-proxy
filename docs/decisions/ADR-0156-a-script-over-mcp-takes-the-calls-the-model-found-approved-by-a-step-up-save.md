---
id: ADR-0156
title: A script over MCP takes the calls the model found, approved by a step-up save
status: proposed
date: 2026-12-21
subsystems: [mcp]
supersedes:
superseded_by:
---

# ADR-0156: A script over MCP takes the calls the model found, approved by a step-up save

## Context
ADR-0154 let a script read an MCP tool only through a saved read, so a tool with required arguments needed the owner to save a read first.
The owner's expectation: "I don't need to add reads anymore and it would be discovered automatically" (plan
`docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room.md`, design companion §4.2).

## Decision
The owner confirmed on 2026-12-21: they cannot add a read by hand because it needs the tool's parameter names, so the model finds the arguments.

We will let `propose_script_source` take `calls`: one to four named MCP calls (`name`, `server`, `tool`, `args`, `fields`) on Allow servers.
Each is made once at propose time through the panel gate; a call whose answer lacks a named field, or that the server refuses, is
refused before any build with the server's own words. The script's input is one JSON object joined by call name. The calls are held in
the stack, per build id, and the client never sends them; the ordinary save route refuses a build that has calls. Saving goes through
`POST /admin/api/scripts/with-calls`, which is step-up (ADR-0150: whatever chooses an MCP tool's arguments needs the passphrase again).
Source kind `mcp-calls`. Restoring a removed script with calls is refused on the ordinary route.

## Consequences
- Existing scripts and `propose_mcp_read` are unchanged; an Allow MCP server with no read now offers the script tool.
- A script may join at most four answers; a run calls them again and fails when a server leaves Allow.
- Saving a script with calls costs a passphrase; restore of one needs a fresh propose.
- Amended 2026-12-21 (`conv_20261221202410`): the builder is told each field from the top of the joined input, under its call's name, as Python
  subscripts (`water_leak at ["rain-sensor"]["data"][0]["values"][0]["value"]`). Told relative to the call's answer, a leading `data` read as the
  script's own variable, and the script printed the answer's `status`. A saved read's picks are told the same way.
- Amended 2026-12-21, **the dry-run dependence check.** The owner approved one new `ScriptBuildRequest` field for it, `Fields`: the label and
  RFC 6901 pointers of every place each call field is read in the input. That is places only, never values, at most 32 fields of 64 places. The
  owner's answer to "Do you approve adding that field to the script builder's request so the check can be built?" was "yes when all done and
  reviewed create pr"; the SDK's locking test records it. After a first dry run passes (`scriptbuild/depends.go`), a field is flagged only when
  two things hold:
  - the answer repeats a text or number of the same call's answer that is at no declared place; and
  - re-running the script, jailed and under the build's context, with that field's values changed gives the same output every time. The changes
    are a boolean flipped, a number pushed to ±(|v|+1)×1000, and a text changed or emptied. A run that fails counts as depending.

  A flagged field spends the build's one re-ask, which names the fields by label and no value. The second script is kept, or the first one if the
  second fails, so the check never fails a build, including a second try stopped by the lane or the time limit (only the owner's cancel or a shutdown discards it). At most 16 extra runs; a field the budget does not reach counts as read. Rejected: requiring the declared value
  in the output, which rejects scripts that map booleans to words, round, or convert units.
- Amended 2026-12-22 (proposed): the calls may take lists of approved values, held and saved with them: ADR-0162.
- Amended 2026-12-23 (accepted): a call is a tool and its arguments, with no fields to declare, and the chat must have seen its answer: ADR-0175.
- Amended 2026-12-23 (accepted), **a script that says it found nothing is asked once more** (`scriptbuild/missing.go`). Builders are told to print "not found" for a value they cannot find, so a script that looked in the wrong place passed the dry run. An answer
  of exactly those words now spends the build's one re-ask. The problem names a key only when it stands in the script's own code, never a text of the data, and says that "not found" may be printed again. In a list, only a key that no row has a value for
  counts; data that itself holds those words is not judged. A second "not found" is kept, so this check never fails a build either.

## Alternatives considered
- **Keep saved reads as the only path** — the owner's flow is discovery.
- **Let the client send the calls on save** — the client could then choose arguments without the model's check or the step-up.

## Links
- `docs/PLANS/cross-cutting/mcp-script-builds-and-tool-room-design.md` §4.2; ADR-0150, ADR-0154.
