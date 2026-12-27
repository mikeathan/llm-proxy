---
id: ADR-0152
title: A scripted source is a short-lived jailed child that transforms JSON and draws nothing
status: proposed
date: 2026-12-18
subsystems: [automation, guardrails, platform]
supersedes:
superseded_by:
---

# ADR-0152: A scripted source is a short-lived jailed child that transforms JSON and draws nothing

Proposed: it is in force when the owner accepts it. The owner asked for rung 3 on 2026-12-18 ("lets do rung 3"; local models as the builder).
Plan: [`panels-rung3-scripted-source.md`](../PLANS/cross-cutting/panels-rung3-scripted-source.md). Direction: owner decision R1 in
[`feature-builder-plugins.md`](../PLANS/cross-cutting/feature-builder-plugins.md).

## Context
Panels show data from a guarded source through six typed pieces. Some asks need a transform no fixed piece does (group and aggregate, join,
compare with yesterday, rules to a status). Reopening ADR-0032's park (a stack as its own process) is not needed: what exists is the one door to
guarded programs, `platform/isolation` over `platform/progexec` and `platform/sandbox` (a Landlock file jail, a refusal of every IP socket and of
`AF_UNIX` for a child with its network off, `io_uring_setup` refused; ADR-0033, SPEC-006 1.15), which the agent terminal and the D0 eval already
use. Constitution II.3 (`CONSTITUTION.md:148`) already requires untrusted scripts to run inside Sandboxing.

Evidence read 2026-12-18: D0 results (`docs/audits/2026-12-18-scripted-source-eval-d0-results.md`): one model, ten small cases, the proposed bar met;
the jail was never tried by a model; it did not stop UDP before 792c9a12.

## Decision
1. **A scripted source is a script plus the shape it was written for.** The service fetches through an existing guarded source and passes the JSON
   to the script as a file. The script's JSON on stdout is mapped to the existing piece kinds. It draws nothing, has no inputs and holds no state.
2. **The script runs as a child through `platform/isolation` only**: `NoNetwork`, a fresh folder holding two files (the script and its input), an
   empty environment, CPU, memory, time and output caps, Python with `-I -S`. **The runner refuses to start unconfined**; a host without a file jail
   gets "scripted sources are unavailable here", never an unconfined run. Linux only.
3. **No operator switch relaxes it.** A script gets no network, no secrets, no Unix socket, no files outside its folder, whatever the settings say.
4. **The builder sees the shape (keys and types), never a value.** A test asserts it, as the eval's does. A model is offered for code only after it
   passes the D0 eval (R2); with no builder role set the feature says "unavailable" and never falls back silently (R2a: a local model is the
   owner's explicit choice).
5. **Saving a script is an ordinary signed-in write, not a step-up one (changed at build time; owner to confirm).** The first draft of this ADR said
   step-up. The stack's pinned rule (ADR-0150, `TestStack_ManifestIsValidAndItsPortsArePinned`) gives the passphrase only to what can call an MCP tool
   or choose its arguments, and a script can do neither: it runs jailed, draws nothing, and is read only through a saved panel, whose own save stays
   step-up. The card shows the script on request, the dry-run result on live data and the fixed "no internet, no files, no secrets" chips. A saved
   script is never offered to a chat (`CallDynamic` refuses it), so a model cannot run one. Amended 2026-12-20: a save, a removal, a restore, a switch and a rename are noted in the change ledger (key `scripts`, kind `script`), and the latest change of a
   script is undone like a panel's (step-up, refused when the script changed since; a removed script comes back from the ledger's own copy and leaves the shelf).
   A script can be **switched off** (`off`, `POST /admin/api/scripts/update`, also a rename; the id a panel reads by never changes): it runs nothing, is not offered to a new
   panel, and a panel already on it shows "this script is switched off". Its code still changes only by a new build. An entry holds two copies of the script (32 KiB cap, `maxChangeBytes`):
   a script near the 16 KiB code cap is noted but its change has no Undo. An undone save puts the script on the shelf, so its code is not lost with the entry.
   Amended 2026-12-22 (many scripts): a script keeps `saved_at`, when its code was saved, and the list is newest first. `DELETE /admin/api/scripts` takes the id repeated and
   removes them in one save, all or none, with the panels that showed only them; one Undo brings them back. Scripts have their own tab beside Panels, because a panel is what is
   shown and a script is what feeds it.
   Amended 2026-12-20 (change a script): a ready build can **replace** a saved script (`POST /admin/api/scripts` with `replaces`, not step-up for the same reason). The owner
   chooses the target on the build card ("Change it" on the Scripts page only preselects it); the model never names a script, so no tool argument can overwrite one. The id,
   the switch and (unless renamed) the title stay, so panels keep reading it; request, code, shape, source and read come from the build. Before the build is taken the
   server checks that the script is still saved, the build is ready, and that no saved piece on the script would show nothing from the build's dry-run result (the panel
   code's own `Resolve`); otherwise `409` with code `panels_blank` and the panel names, which `force` overrides. A replace adds nothing, so it is allowed with the list full
   and `propose_script_source` still builds then. The ledger notes it as `changed`; Undo puts the old code back under the same id.
   Amended 2026-12-21 (a replaced script may have no panel, `conv_20261221202410`): after a replace, and when a replaced card is shown again, the card
   reads the saved panels. If one draws the script it says so and drafts nothing, as before. If none does, it offers the panel step ("Add panel to
   dashboard", the same path as a new script), and if the panels cannot be read it claims nothing. A full list still preselects a script to replace, and
   the card now says the list is full and which script the build replaces. Its note is true either way: any panel on the script reads the new one, and
   the card offers to add one if none does.
6. **A script that fails, exceeds a cap or returns an unmappable shape shows a named problem on its piece**; it never shows a stale value as
   current and never guesses a missing key.

## Amendment 2026-12-18: the Script port (proposed)
The Agents stack cannot import core (ADR-0032) and the `Isolation` port runs only programs from the core's own table, so a stack reaches the runner
through one new port, `Script` (`stacks/sdk/ports.go`; core side `core/stackport/script.go`). The owner approved it on condition that it is safe
("for the new sdk port script, assuming thats safe"); the checks that decide that are below.
- **Narrow:** a request is the code, the recorded shape and the input, and nothing that names a program, an argument, a limit or a switch (a test pins
  the three fields). The core fixes the interpreter, the jail, the limits and the timeout, and runs `scriptsource.Apply`.
- **Bounded:** code 16 KiB, input 4 MiB, output 64 KiB (the SDK and the runner hold the same numbers; a test compares them). At most 2 scripts at once, a third
  is refused at once with `CodeUnavailable`, never queued (each may use 256 MiB and 5 s of CPU, and panels refresh on their own timers). `-race` run.
- **Always given:** the host refuses to start a stack whose required port is missing, so the port is never nil; a host with no file jail answers
  `CodeUnavailable` and the rest of the Agents stack (sources, panels, watches) is unaffected.
- **Fixed sentences:** a failure carries the named problem's own sentence and never the script's output or error text. Amended 2026-12-19: a build's dry-run failure may also carry the Python error *name* from a fixed list and the *line* of the model's own code it was raised on (`scriptsource.Diagnose`); the error's own message is never kept, because it can quote a value of the data. The same one line, and nothing else, goes to the builder for one repair try (`scriptsource.RepairPrompt`), so the builder still never sees a value.
- **The build loop and its trace (amended 2026-12-19, after build `63a8faf3…` ran the input's shape as a script):** a reply is read line by line (`scriptsource.fencedBlocks`): the first `python` block wins, else the first bare block that does not open with `{` or `[`; `<think>` text and a block never closed are ignored, and a block that opens like JSON is no script. A reply that held no script at all (not one that failed the storage checks) is asked for again once, on the first try only, with the form named; it is never handed back as "the script" to repair. A repair that writes nothing still ends the build on the crash. `Config.Trace` writes two app-log lines per try (`script build reply`: try, re-ask, kind, the language of each fenced block, size and the first 300 characters of the reply; `script build dry run`: the same fixed sentence the card shows, and the first 120 characters of the script that was run). The log is the operator's and is not served to the owner or a model. What it holds is the model's own words, written from the request and the shape, never a value (the builder is sent none) and never the script's output or error text.
- **Output is untrusted data:** a stack shows it as text in a typed piece and never gives it to a model as instructions (Constitution V.2).
- **`/proc` (a gap found 2026-12-18, closed the same day):** the jail grants every guarded program `/proc` (Go and git need it), which let a script read the
  command line of every process the kernel shows it (a token on the owner's own `curl -H "Authorization: ..."`). Decided with the advisor: **a script profile
  without `/proc`**, not `ProtectProc=invisible` (that hides only other users' processes, needs root, and leaves the service's own children visible).
  `isolation.Profile.NoProc` (a tightening, never a relaxation; not on the SDK `Isolation` port) drops `/proc` from the Landlock read list of that run only; the
  runner sets it. Python (`-I -S`) starts and runs without it. Tests: `TestRunCannotReadOtherProcessesCommandLines` (a separate process with a canary in its
  argv; a mutation with `NoProc` off fails it), `TestRunCannotReadWhatProcKeepsFromAChild`, and `proc denial` in the isolation conformance suite. The kernel
  already refused a child another process's environment, executable, working directory and open-file targets.
- **Not covered:** the root checks have not run (`scripts/check-sandbox-under-unit.sh`, the helper tests, **and one real scripted run under the unit's
  hardening**: the script probes only sockets and seccomp, so `MkdirTemp` under `ProtectSystem=strict`, `prlimit`, `python3` and `-I -S` are unproven there).
  The runner's own tests were run under the unit's hardening through `systemd-run --user` (`ProtectSystem=strict`, `ProtectHome=read-only`, `PrivateTmp`,
  `MemoryDenyWriteExecute`, the syscall filter, `NoNewPrivileges`; not `User`, `Group` or the capability set, which need root): all pass. That is not the root check.
  `stacks.go` already wires the runner into the service, so the next build contains it: **no deploy before the root checks.**

## Where the code is written (decided 2026-12-18, advisor; replaces the first draft of this section)
The chat model must not write the code: it has seen the source's values and any text injected into them, which is what shape-only exists to prevent (R2).
`propose_script_source` therefore takes **the request and a source name, not code**, reads the source's raw JSON answer and hands it to the core, which
**builds in the background** (`core/scriptbuild`, through the Script port's `StartBuild`, `Build`, `CancelBuild` and `TakeBuild`):
- **The builder sees the request and the shape only** (`scriptsource.BuildPrompt`, the prompt the D0 eval measured; a test holds that no value reaches it).
- **It is asynchronous**: a build takes one to four minutes on a local model, longer than a chat tool call may wait. The chat gets a build id and a card in
  a building state; the state is read from the core by id, so it survives a reload. One build at a time. A build is kept 30 minutes; `TakeBuild` hands the
  code to a save once and forgets it.
- **It is background work that yields to the owner's chat**: for a model on this computer it is a preemptible job of the run lane (`admitLane`), so it
  waits while a chat or a job runs (state `waiting`), never starts under a chat, and is stopped, with its own fixed sentence, when a chat needs the model.
  The model's time (10 minutes a call since ADR-0167) starts after the lane is won. A cloud model holds a cloud-lane slot (amendment below).
- **Which model builds (amends R2, R2a):** the owner's chosen assistant model (`SelectModels`, the mechanism the Model port already uses), not a separate
  Models-page role: no model swap, the resident local model, and it never falls back to a model the owner did not choose. Cost: if the owner switches the
  assistant to a model D0 never measured, that model builds scripts. Qwen3.6 35B A3B (resident) and LFM2.5-24B-A2B both passed D0. A configurable role stays
  a later option.
- **Budget:** the build asks for up to 12000 tokens (the model's own cap is lower on this host: 4096), a reply cut off is refused, so half a script is never
  kept. D0 evidence at that budget: see the Qwen results.
- A failed build has one fixed sentence per reason (the data cannot answer, no usable script, failed on today's data, no model chosen, model error, too slow,
  cancelled, a chat needed the model); the model's own words are never shown as a reason.

## Not decided here
Interactive widgets (rung 4: HTML or JS in the browser) stay not approved (since decided by ADR-0159, 2026-12-22). The runner never runs JavaScript in this ADR; a second language is a
separate decision.

## Consequences
- A new runner package and a source kind; `scripts/check-sandbox-under-unit.sh` must pass before a deploy that contains the runner (pitfall 68).
- Each run costs a process start; caps bound the damage of a bad script, and a refresh period bounds how often one runs.
- Network off is all or nothing (pitfall 96): data a script needs from the LAN comes through the guarded source, not from the script.
- The conformance suite (`isolationtest`) is the test of every guarantee above; the runner adds hand-written escape attempts, since a model has
  not yet tried one.

## Amendment 2026-12-19: a saved script's panel is drafted by the stack, not asked of a model
A script draws nothing, so "added" was a dead end: the owner had a row under Panels, Scripts and nothing on a board. `POST /admin/api/scripts/panel`
(`stacks/agents/scripts_panel.go`) runs the saved script once, drafts the one piece its answer's shape calls for (a list of records is a table with a
column per plain key, a plain list a list, a number a number, a text a text, a record one piece per plain key) and answers it as the draft the panel
card holds. Nothing is saved: the owner previews and adds it, and that save stays a step-up write. Rejected: asking the chat model to call `propose_panel`
on a `script_*` tool, because a chat cannot call it (`CallDynamic` refuses it, above) and would guess the paths blind, and a wrong path hands the start of
the script's answer back to the model as a tool result. The answer's keys become paths and headings as text only; its values are not read.

## Amendment 2026-12-20: one card, one press; the panel is no longer a second card
The 2026-12-19 amendment offered the drafted panel as the chat's own panel card, so a script cost three prompts: the script card, its "Show it in a
panel" step, and the panel card (drawn above it), and the last two stayed on screen after adding. The script card now does it in one press, "Add to
dashboard": save the script, draft its panel (`POST /admin/api/scripts/panel`), add it (`PanelsService.add`, step-up as before) and put it on Home
(`placeOnHome`). A script that saved but whose panel did not keeps its id, so the retry repeats only the panel. The panel is still never added by the
assistant, and the owner no longer previews it first (the script's own result is on the card). A closed build (404 after 30 minutes) first looks for a
saved script with the same source, read and request and shows it as added; otherwise it says plainly that the build is no longer kept, without error
styling. The running card shows its stage and, from the second step on, a step log drawn from the polled stage (counts only: the model's text is still
never exposed). It is drawn inside the conversation's scroll area, after the last answer (`ChatMessages` slot `after-turns`), not as a bar above the input.

## Amendment 2026-12-21: the build asks the panel step's own test, and a record of records is drawn
A live build (`conv_20261221071936`, "garden temperature, attic leak sensor, weather alert") printed one record with a nested record (or null) under each key. It
passed the dry run, was saved, and then "Add to dashboard" failed with "nothing a panel can draw": the build only checked that the answer was JSON and not empty,
and the panel step is the only code that knows what a panel can draw. Three changes, one rule: **a script that cannot be shown is not a ready build.**
1. `agents.ScriptAnswerProblem` (`stacks/agents/scripts_panel.go`) is the one test, and the panel step and the build share it. The build gets it as
   `scriptbuild.Config.Drawable` (wired in `internal/app/stacks.go`, the only file that may import a stack). An answer it refuses fails the try; the builder is
   told (`RedrawPromptFor`: the script ran, a panel cannot draw what it printed, and the shapes that work) and the second refusal fails the build with the reason.
   The reasons are fixed sentences that hold no key or value of the data, so they may go to the model and the owner as they are.
2. A record whose every value is empty (a null for each thing the script looked for) is an empty result: written again once, then kept as the true answer
   ("nothing matched"), and the panel step says so in its own words (`whyAllEmpty`), not "nothing a panel can draw".
3. The drafter draws one level of records inside a record, one piece per plain key at `key.sub`, and a true/false alone as a text. Null and anything deeper are left out.
The user text of every build now says what a panel draws and to print "not found", never null (`drawRule`); the system prompt is unchanged.

## Amendment 2026-12-21: records that share no key are drawn as pairs, not a table
A script often prints one record per thing asked for, each with its own keys; as a table that is a diagonal of dashes. A list of two or more records
with no plain key in common is now drafted as one piece per key, read at `[i].key` (`separateRecordPieces`, `stacks/agents/scripts_panel.go`). Any
shared key keeps it a table.

## Amendment 2026-12-21: a script names its values, and a card shows the panel, not JSON
A live build (`conv_20261221214235`) printed `[5.5, false, "none"]`: drawable, saved, and unreadable as three bare lines under a title cut mid-word.
1. A first script that prints different things as a list of bare values (mixed kinds, or values of two or more declared fields) gets the build's one
   re-ask (`backend/internal/core/scriptbuild/names.go`). The check never fails a build: the first script is kept if the second one fails.
2. A number printed as it was read, rounded or not, under a key that holds its field's label takes the unit its field declared
   (`stacks/agents/script_declared.go`). A converted, summed or counted number gets none: no unit is better than a wrong one.
3. `GET /admin/api/scripts/build` answers `preview` for a ready build, drawn from the dry run's result by the panel's own code.
4. `propose_script_source` takes an optional `title`. Without one the name is the start of the request in whole words.
5. A build put in place of a script made for another request takes the new name, and the panels that showed only the old script are drawn again
   (the step-up panel save, same id). "Change it" keeps the name and the panels. A panel that also shows something else is never redrawn.

Rejected: labelling the values of a bare list by matching them to the declared fields when the panel is drafted. A sorted or filtered list changes its
order later, and the saved panel would then show a value under another's name.

## Amendment 2026-12-21: the chat's model writes the script
Replaces "Which model builds" above. `SelectModels` was chosen so no model is swapped, but a chat may run on another model than the assistant's: the build of
`conv_20261221214235` unloaded the chat's model, loaded the other for 30 s, waited for 7,174 tokens of it, and left the next message to swap back.
The build is now asked of the model of the chat that asked (the run's context names it, `scriptBuildModel`), and of the owner's assistant model when the
chat named none or its model has left the catalogue. Both are the owner's choice; a cloud chat builds in the cloud and still sends
only the request and the data's shape. Cost: a chat on a model the D0 eval never measured builds with it; the dry run and the one repair are the guard.
A reply whose reasoning ends in a `</think>` with no opening tag is read after it, so a draft script in the reasoning is never the one that runs.

## Amendment 2026-12-27: a cloud build takes a cloud-lane slot
A build on a cloud model took no lane, so the run pill and the dashboard showed the cloud lane at 0 while the Lab was generating. Every build now holds
its model's lane (`scriptBuildAdmit`), and a cloud one is labelled with its model and provider. Cost: it counts against the cloud limit, so it can wait
when that lane is full, and a chat that finds the lane full takes its slot, after which the build goes back to the queue like a local one.
