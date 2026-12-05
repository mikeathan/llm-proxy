---
id: ADR-0103
title: top_processes reads the process table only when asked, keeps process names only, and is offered in the owner's chat
status: proposed
date: 2026-12-03
subsystems: [admin-ui, platform]
supersedes:
superseded_by:
---

# ADR-0103: top_processes reads the process table only when asked, keeps process names only, and is offered in the owner's chat

## Context
The owner wants to ask "what is using my memory or CPU?". Nothing answered it: `/admin/api/runtime/processes` lists model servers, and the
service footprint (`platform/metrics/footprint.go`) measures only llm-proxy and the model server, on purpose never walking the process
table. The terminal could run `ps`, but that leaves the answer to the model's command and prints whole command lines.

## Decision
We will add a read-only built-in tool `top_processes` (system category). It reads the whole process table twice, one second apart
(`metrics.ReadProcessTable`, gopsutil, already a dependency), only when called and never on a poll. It answers the machine's CPU, memory and
swap, and the ten processes using the most memory and the most CPU, fewer when the chat keeps less (`proxy.FitCount`). A process is kept
by its **short name and id only, never its command line**, because arguments carry keys and tokens and the answer goes to a model, which
may be a cloud one. Names are cleaned, bounded to 64 characters and fenced as this computer's data. It is offered in the owner's attended
chat only, like `host_check` (not an unattended run, not a connector chat), and dropped on an 8K window like `draft_setup`. Its line is
under "This computer" on the capability panel.

## Consequences
- One call costs a second and two reads of every process; nothing runs when no one asks.
- A process another user owns may be unreadable to the service account; the answer counts those and says so.
- An automation cannot use it (for example "tell me when memory is over 90%"); that needs a new decision.

## Amendment 2026-12-05 (v0.176.0): totals by program
One process at a time hides a program that runs as many small processes: a browser with thirty helpers can use the most memory while none of its helpers makes the top ten. The answer also carries `most_memory_by_program` (processes added by their short name, with a count). It is still names only, inside the same fence, with fixed header wording that says totals are by name, that programs sharing a name are added together and that shared memory is counted more than once. The list is compact JSON so three lists fit the 3000-character cap at 9 rows each (ten before); the tool's manifest description is unchanged, the result's header says what the list is.

## Alternatives considered
- **The terminal's `ps`/`top`.** Prints command lines, depends on the model's command and the sandbox's view.
- **Extend the footprint endpoint.** It is a panel poll that must stay cheap; walking the table there costs every open panel.
- **Send the user name too.** Not needed for the question; left out.

## Links
- SPEC-003 2.107, SPEC prompt profiles 1.12, `backend/internal/platform/metrics/processes.go`, `backend/internal/core/tools/processtool/`.
