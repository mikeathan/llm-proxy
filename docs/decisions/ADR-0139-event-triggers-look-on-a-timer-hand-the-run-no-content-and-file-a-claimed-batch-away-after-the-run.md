---
id: ADR-0139
title: Event triggers look at a folder or a page on a timer, hand the run no content, and file a claimed batch away after the run
status: accepted
date: 2026-12-12
subsystems: [automation, autonomy]
supersedes:
superseded_by:
---

# ADR-0139: Event triggers look at a folder or a page on a timer, hand the run no content, and file a claimed batch away after the run

## Context
`docs/PLANS/ARCHIVE/autonomy/event-driven-triggers.md` (proposed 2026-10-04) planned `after`, `file` and `watch` triggers. Its open decisions had recommended answers (D1 move a
processed file to `inbox/done/`, D2 a 5-minute minimum watch interval, D3 same workspace only, D4 chain depth 5), and the owner asked on 2026-12-12 to finish the open
items, which this takes as yes to each recommended answer. Built since the plan: `RunReason` (ADR-0117), which the plan reused.

## Decision
- **Look on a timer, do not subscribe.** A `file` trigger reads its folder every 5 s through the workspace's `os.Root` (no symlink or `..` reaches out; dotfiles, folders and
  links are never listed). A file is complete when its size and time held between two looks. The plan's second `fsnotify` watcher is not built: a directory read is
  cheap, has no inotify limit and behaves the same on every platform. A `watch` trigger fetches through `NetworkTools.FetchURL`, so the guardrails, size cap and redirect
  checks apply, and compares a hash it stores beside the seen ledgers (outside the agent's jail).
- **A run is handed no content.** The plan passed a diff and item lists to the prompt. That would carry a page's or a file's text into the model through the trigger. The run
  gets a recorded `RunReason` (history only, ADR-0117) and, for `file`, one fixed paragraph that names the owner's folder and pattern. The task reads the page or the files with
  its own, guarded tools.
- **Claim, then file away.** A run claims the complete files present when it starts and moves them to `done/` (or `failed/`) when it ends; a stopped run moves nothing. A file
  that lands mid-run stays and starts the next run. The lane's one-pending-rerun rule needs no list of events.
- **Never dropped.** `skip_if_busy` does not apply to an event trigger: the fact happened, so a busy lane queues it.
- **Loops are refused when saved**, by one pure function the API and the dispatcher share; chains are capped at 5.

## Rejected
- **fsnotify on workspaces:** inotify limits, editor temp files, and a second code path for "is the file finished"; polling is simpler to prove and test.
- **A diff of the page in the prompt:** an injection surface and a new prompt path for no gain over letting the task fetch the page.
- **Cross-workspace `after` (D3) and DAG editing:** the workspace jail and lock stay simple.

## Consequences
- A file can wait up to two looks (about 10 s) before a run starts. A very large folder is worked through 200 files per run.
- The page text a watch compares is the fetch tool's text (markup stripped, capped), so a change below the cap or in markup only is not seen.
- An automation that writes into its own watched folder would start itself again: keep outputs out of the inbox (not enforced).
