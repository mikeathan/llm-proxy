---
id: SPEC-011
title: Reminders
version: "1.14"
status: stable
last_updated: 2026-12-17
constitution_references: [II.2, II.14, V]
related_specs: [SPEC-009, SPEC-001]
supersedes:
---

# SPEC: Reminders

## Changelog

- **1.14 (2026-12-17)** — **Clearing up: follow-ups can be deleted, the history cleared; a follow-up run does not message the owner itself.** (a) A finished follow-up (done, failed, missed, cancelled) is deleted with `DELETE /admin/api/followups/{id}` (204; a waiting or running one is 409 "cancel it first"; 404 unknown), and every finished one at once with `POST /admin/api/followups/clear-finished` → `{cleared}`; the waiting and running ones stay. (b) `POST /admin/api/reminders/clear-history` → `{cleared}` deletes every finished reminder (done, missed, failed, and the cancelled ones nothing shows); the scheduled and paused stay. Finished reminders are still never removed on their own. (c) A follow-up run is never given `notify_user` (beside `schedule_followup`): the service sends its answer to the owner, so a run that also messaged the owner sent twice or was stopped by the approval guardrail and reported that as its answer; its framing says the reply is sent for it. A goal's check is not given `notify_user` either: the service decides when the owner is told (§2.12). (d) The Reminders page shows the waiting follow-ups and folds the finished ones under **Finished · N** (open when nothing waits) with **Clear finished**; a follow-up's note is drawn small and folded to two lines and its answer is model markdown drawn through the safe renderer, folded with **Show more**; Cancel, Delete, Clear finished and **Clear history** (on History) ask first. Rows are two columns from `sm` up (text | status and actions). The follow-up list is one shared poller for the page and the dashboard card, and a refresh that fails keeps the list it had. (e) The reminders table has an index on `event_at`, which the app-wide events poll filters on. Tests: `followup/service_test.go`, `followup_handlers_test.go`, `prompts/followup_task_test.go`, `stacks/reminders` `store_test.go` and `stack_test.go`, `FollowUpRow`, `Reminders`, `useFollowUps`, the services, `e2e/reminders.visual.spec.ts`.
- **1.13 (2026-12-13)** — **Make this a goal, from a chat.** The assistant composer's **Goal** button (the + menu on a phone) asks `POST …/goal-draft` (SPEC-007 1.32) and opens the Reminders page with the new-goal form's first box filled with the owner's first words in that chat and the chat's workspace (`?goal=<key>`; the words wait in a one-shot store and the key leaves the address once taken). Nothing is started until the owner presses Start goal. A goal made this way has the workspace's unattended grants like any other, not the chat's tool list. No new field or route on the goals API.
- **1.12 (2026-12-13)** — **Standing goals (ADR-0143).** An outcome the owner states once, worked at over days. §2.12; the API in §4. A goal is a record in `goals.json` with a bounded journal; its timer is a `goal-<id>` ref in the stack, routed by prefix in `followUpPort.Fire`. New tools `propose_goal` (attended chat) and `report_goal_progress` (a goal's own run only); the Reminders page has a Goals section. Tests: `core/goals`, `goaltool`, `goal_handlers_test.go`, `app/goals_test.go`, `GoalsPanel.component.test.ts`.
- **1.11 (2026-12-12)** — **A failed follow-up says why.** A run that ends in error keeps its error on the record's `note` (one line, at most 300 characters), shown on the Reminders page (two lines, the whole text on hover) and in the notice to the owner. The notice has a 30-second deadline and a send that fails is logged. A follow-up for a workspace that does not exist is refused when it is made (`invalid follow-up`), not when the timer fires. Finished follow-ups are kept 20 per workspace (unchanged). No new route or field.
- **1.10 (2026-12-12)** — **Follow-ups on the dashboard card.** The `reminders` dashboard card lists the assistant's waiting and running follow-ups together with the upcoming reminders, soonest first, each follow-up marked "Assistant follow-up"; the rows have no actions (a card shows and links, ADR-0064), snooze and cancel stay on the Reminders page. A follow-up list that cannot be read leaves the reminders as they were. A run's details show **Why it ran** from its recorded reason (SPEC-007 1.28). No new route or field.
- **1.9 (2026-12-05)** — **Follow-ups (ADR-0117).** The stack holds a *timer* (table `timers`: `ref`, `fire_at`) and two tools of its own, `reminders_timer_set` and `reminders_timer_cancel`, reached only through the core; when one is due it calls the new `followup` port, `Fire(ctx, ref)`, by id only (nil settles it, not-found drops it, unavailable retries after a minute). The core holds the note and runs it (`schedule_followup`, category `reminders`, attended runs only): at most 10 open per workspace, 15 minutes to 30 days ahead, no wider than the chat's tools, model and network scope, depth 1, more than 12 hours late is missed. Routes: `GET /admin/api/followups`, `POST /admin/api/followups/{id}/cancel` and `/snooze` (1 minute to 24 hours). The Reminders page lists them.
- **1.8 (2026-12-05)** — **Snooze.** A scheduled reminder can be pushed later from its row (10 minutes, 1 hour, 3 hours, tomorrow) through a ninth route, `snooze`, with `{minutes}`: 1 minute to 24 hours, counted from the later of its due time and now, refused unless the reminder is scheduled or if the new time would pass its end date. It clears the failed-attempt count. ADR-0117 (a follow-up run) is design only.
- **1.7 (2026-11-19)** — **Reminders are a stack** (ADR-0068; plan `reminders-stack`). Behaviour the person sees is unchanged: the same eight routes with the same JSON, the same reply
  sentences, the `(late) ` prefix, the 50-open and 15-minute limits, the revision guard and the error words. What changed under it: the code is `stacks/reminders`; the rows are in the stack's own
  database (`reminders.db` in the data folder, created by the first write) and the rows of the main database's `reminders` table are copied in once, inside the stack's start and before it answers anything (ids, status,
  revision, attempts, outcome and times kept; the old table is left in place and no longer read); sending goes through the `notify` port (the core sends the owner's text unchanged as plain text to an
  enabled connector, at most 16 KiB) and cron is evaluated through the `schedule` port over the one grammar automations use. New: a module switch, `reminders.disabled` (an off flag in the
  existing `reminders:` settings; the Settings form never changes it). While it is off nothing is delivered, a create or edit is refused with "Reminders is switched off: switch it on under Stacks"
  (409 on the routes), and what fell due is handled by the late/missed policy when it is switched on. A factory reset now erases the reminders (before, they survived it); the assistant's reminder tools are not offered while the module is off. The page moved under Stacks with a Modules tab (SPEC-003 2.73).

- **1.6 (2026-10-18)** — The web UI is told when a reminder fires. Until now the "in-app notice" was only the saved row,
  read when the Reminders page was opened, so a reminder that went to Telegram (or to the web UI alone) gave the open web UI
  no signal. Each final outcome (`due`, `late`, `partial`, `failed`, `missed`) is now saved on the reminder in the same
  write as the state change (`event`, `event_at` in unix milliseconds, `Update` only: a retry still pending saves none, so
  one reminder never reports three failures), under a time that only ever goes up (`Service.nextEventTime`) so a cursor
  cannot skip an event. `GET /admin/api/reminders/events?after=<ms>` returns the events after a cursor, newest first, at
  most 20, plus the cursor (always the server's newest event time); with no `after` it returns no items, only the cursor,
  so a client that has just opened announces what happens from then on. Which events the web UI is told about
  (`Reminder.AlertsWebUI`): a failure or a miss always, because the web UI is the only place those are reported; a
  delivery only when the web UI was one of its places: the default and the in-app choice, not a reminder sent to one named
  connector. The web UI shows them on the notification bell, the Reminders tab badge and a toast (SPEC-003 2.12).

- **1.5 (2026-10-13)** — Several channels. A reminder that names no channel goes to the **web UI and to every enabled
  connector the owner has not ticked off**, so enabling Telegram is enough for reminders to reach it and a connector
  enabled later is included without setup. The setting `reminders.default_connector` (one type) is **removed** and
  replaced by `reminders.skip_connectors` (the types ticked off; unset = none skipped); an old `default_connector` key
  in `settings.yml` is ignored. Settings shows "Deliver reminders to" with a switch per enabled connector and the
  resulting list; a reminder's own "Default" choice names where it goes now. Delivery to several connectors succeeds
  when at least one takes it: a connector that failed while another succeeded is recorded (`last_error`, event
  `partial`) but **not retried**, because a retry would repeat the text on the channels that already have it; the
  reminder fails and is retried only when every connector fails. A named channel still means that one connector only
  (SPEC §2.4 otherwise unchanged).

- **1.4 (2026-10-13)** — Creating a reminder no longer needs the model to do calendar arithmetic or a person to state
  their timezone. (a) **Local clock on every turn:** a context note appended to the turn's user message, for the model only and never
  stored, carries `Now (<zone>): Mon 12 Oct 2026 20:29 (UTC+01:00)` and the next 14 days, so "Sunday the 18th" is read off
  it and the date is right however long the conversation has been open (the system prompt stays byte-identical). (b) **One chat zone:** a conversation reports
  `reminders.ChatZone(owner, browser)` — the owner setting, else the zone the browser reported, else UTC (connector
  messages have no browser zone) — and `schedule_reminder` reads a local `when` in that zone unless the user named one
  (`models.WithChatTimezone`). (c) **`when` takes a local date and time** (`2026-10-18 20:00`, no offset);
  RFC 3339 with an offset still works and wins. (d) **`/remind <when> <message>`** is a slash command answered in code
  with no model (`core/commands`, grammar in §2.11); the same registry serves the web chat (`GET /admin/api/commands`,
  `POST /admin/api/commands/run|preview`) and every connector through the inbound webhook, where a reminder is
  answered on the channel it came from. The chat box shows a command menu, usage and a live preview.

- **1.3 (2026-10-12)** — Edit gaps and pause. (a) A finished reminder (sent, missed, failed) is **rescheduled** by editing
  it: it becomes scheduled again with its failure record cleared; a cancelled one stays closed. (b) An edit can turn a
  one-off into a repeating reminder and back. (c) Reminders can be **created** from the UI (`POST /admin/api/reminders`;
  zone = the browser's, else the owner setting, else UTC; creator `ui`). (d) A repeating reminder can be **paused** (new
  status `paused`: listed, counted against the open limit, never fires, still cancellable), **resumed** (next occurrence
  after now; what was silenced is not replayed; refused if its end date has passed) and have its **next occurrence
  skipped**. (e) Concurrency: a reminder carries a revision counter bumped by every user change; the delivery loop writes a
  result back only if the revision is unchanged, so a send that was in flight can no longer overwrite an edit, pause or skip
  made meanwhile (the user's change wins).

- **1.2 (2026-10-12)** — A connector is used only because it was named, chosen as the default, or is the one the
  request came through — never because it happens to be the only one configured. A reminder with no channel and no
  default now goes to the web UI only (previously the single configured connector was picked). The Settings option
  "Automatic" is now **Web UI only**; a reminder's own channel choice "Default channel" follows the setting. Internally,
  where a reminder goes is decided in one place (`ChannelPolicy`, `stacks/reminders/channel.go`) and what a delivery
  outcome does to a reminder in one pure function (`Policy.Advance`, `transition.go`); behaviour of retries, late and
  missed handling is unchanged.

- **1.1 (2026-10-11)** — Managing reminders. The Reminders page (SPEC-003 2.9) lists, edits and deletes them through
  `PUT` and `DELETE /admin/api/reminders/{id}` (§4). An edit replaces message, time or recurrence, end and channel under
  the same rules as creation, keeps the reminder's timezone, starts delivery afresh (attempts reset) and re-arms the
  loop; a refused edit changes nothing (400) and an edit or delete of an unknown or no-longer-open reminder is a 404.
  `in-app` is a valid explicit channel. Delete removes a reminder in any status; a delete made during a send wins.

- **1.0 (2026-10-11)** — First version. The assistant can store a one-off or recurring reminder and the service delivers
  it verbatim at the right time. This is the reminder half of the proposed Agenda plan
  ([`agenda-reminders-and-followups.md`](../PLANS/ARCHIVE/autonomy/agenda-reminders-and-followups.md)); self-scheduled follow-ups
  (runs) and `RunReason` remain in that plan and will extend this SPEC.

## 1. Intent

"Remind me tomorrow morning to call the bank." The reminder text is delivered exactly as stored, at the time given, to a
chosen connector or the default one. No model runs when it fires, so it costs nothing and cannot be garbled.

## 2. Functional requirements

1. **Creation.** The agent tools (attended runs only — hidden from and refused to unattended automations, which may be
   steered by content they read) `schedule_reminder`, `list_reminders` and `cancel_reminder` (category `reminders`) are the
   only creators. `schedule_reminder` takes `message` and exactly one of `when` (a local `YYYY-MM-DD HH:MM` in the conversation's zone, or RFC 3339 with offset) or `cron` (five
   fields or a descriptor — the one grammar of `core/automation/cron.go`, no seconds), plus optional `until`, `timezone`
   (IANA) and `connector` (a connector *type*, e.g. `telegram`).
2. **Echo.** The tool result states the id, absolute local time, timezone and channel; the model must repeat it so a wrong
   guess is visible. Vague phrases map in the tool description: morning 09:00, afternoon 14:00, evening 18:00,
   tonight 20:00, in the reminder's timezone.
3. **Validation (refuse, store nothing).** Blank message; both or neither of `when`/`cron`; a time in the past or more
   than a year ahead; an unknown timezone; a recurrence that fires more often than every 15 minutes or has an `until` in
   the past; a named connector type that is not configured; more than 50 open reminders.
4. **Channel.** A named connector is used as given (`in-app` is a valid choice). Otherwise a request that arrived through a
   connector (chat app) is answered on it if it is still configured (`models.OriginConnector`, set by the inbound webhook
   run). Otherwise the reminder follows the default: **every enabled connector not listed in `reminders.skip_connectors`**
   (none enabled, or all skipped, means the web UI only). Where a reminder goes is decided in one place
   (`ChannelPolicy.Resolve`) and no connector name is hard-coded. The choice stored on a reminder is "" (follow the
   default, resolved at send time), `in-app` or one connector type. The web UI list always has every reminder and its
   outcome.
5. **Timezone.** `timezone` argument → `reminders.timezone` setting → `UTC` (never a bare "Local", which names no zone a
   user or browser can read). A connector-originated chat
   reports the owner zone (`reminders.timezone`, else `UTC`) to the agent instead of a hard-coded `UTC`
   (`WebhookHandler.OwnerTimezone`). The zone is stored with the reminder, so recurrence follows that zone across DST.
6. **Delivery.** One timer loop (`reminders.Service.Run`, started with the Reminders stack by the app lifecycle, tethered to the root context)
   sleeps until the earliest scheduled time and is woken by create/cancel. Text is sent through
   `CommunicationTools.NotifyAllPlain` with a 30 s timeout: a connector with a `SendPlain` path (Telegram) sends it with
   no markup parsing, so a Markdown link or `*x*` arrives as typed. A one-off becomes `done`; a recurring reminder advances to its next
   occurrence after now (never replays missed occurrences).
7. **Late and missed.** Overdue by ≤ 2 min is on time. Overdue up to 12 h (service was down) is delivered with a
   `(late) ` prefix. Overdue more than 12 h becomes `missed` (recurring: advances) and is **not** sent to a connector.
8. **Failure.** A failed send is retried after 1 min, then 5 min; after 3 attempts a one-off is `failed` with the error and
   a recurring reminder reports the failure and moves on to its next occurrence. A reminder is never `done` unless a send
   returned nil for at least one connector (or it goes to the web UI only). With several connectors a failure on one
   while another succeeded is recorded and not retried (§Changelog 1.5). Delivery is at-least-once: if a send succeeds but the store cannot save
   the result, the reminder is held back 30 s and may be sent again; a connector that fails after part of the text
   was sent can repeat that part on retry.
9. **Cancel wins.** A state write only applies to a reminder that is still `scheduled`; a cancel made while a send is in
   flight is never reversed.
10. **Verbatim.** The message is stored and sent as text; it is never interpreted, templated into a prompt, or logged.
11. **`/remind` grammar.** `/remind <when> <message>` (also `/remind@bot` in Telegram). `<when>` is read from the left by
    `reminders.ParseCommand` and the first word that is not part of it starts the message, kept as typed. Day: `today`,
    `tomorrow`, `tonight` (20:00), `[next|this] <weekday>` (the next one, never today), `18[th] [of] oct [year]`,
    `oct 18 [year]`, `18/10[/yyyy]` (day first), `2026-10-18`; a month and day already past mean next year. Time:
    `[at] 8pm | 8:30pm | 20:00 | noon | midnight | morning | afternoon | evening` — a bare number is not a time. A time alone (`8pm call mum`) is today if still ahead, else tomorrow. A day with no time
    means 09:00. `in 2h | 30 minutes | 3 days | 1 week`. Recurring: `every day|weekday|weekend|<weekday> [time]` (cron).
    A word ending in `:` closes the time part (`tomorrow 9am: March for charity`). Anything unreadable is refused with
    the word named and the usage; nothing is stored. The same validation as the tools applies (`Service.Plan`).

12. **Standing goals.** The owner makes one on the Reminders page (outcome, how to know it is done, limits, workspace, how often, when to stop) or accepts the assistant's `propose_goal` suggestion; the assistant never starts one. States: `proposed`, `active`, `running`, `paused`, `waiting_for_you`, `blocked`, `achieved`, `abandoned`, `dismissed`; only the table in `goals/transitions.go` moves between them (409 otherwise). Each check is one unattended run with the grants of the chat or workspace that made the goal (never `schedule_followup`, `propose_goal`) plus `report_goal_progress`, which reports `none | some | done_candidate`, a summary, findings, a question and the time it wants to look next. The service, not the model, applies it: the next check is held between 1 hour and 7 days and at the deadline; 4 checks a day at most (UTC); 3 in a row with no progress make the goal `blocked`; a done candidate or a question makes it `waiting_for_you`; the deadline (30 days by default, 90 at most) pauses it. A run that does not report, or fails, counts as no progress. The owner is told (through the attention policy) only for a finding, a question, a done candidate, a block or a deadline, never "nothing new". The owner's steering words are journal lines the next check reads beside, never over, the outcome. At most 5 goals in progress per workspace; the journal keeps 40 entries of 600 characters.

## 3. Data model

Table `reminders` in the stack's own SQLite database (`stacks/reminders/store.go`, file `reminders.db`): `id, message, fire_at (UTC unix),
cron, until_at, timezone, connector, status (scheduled|paused|done|cancelled|missed|failed), rev, attempts, last_error, created_by,
created_at, event, event_at (unix milliseconds)`. Settings (`settings.yml`, `reminders:`): `skip_connectors` (list), `timezone` and `disabled` (the module's switch, off flag); all optional. The Settings form saves the first two whole and keeps `disabled`;
timezone validated at save (400).

## 4. API

`GET /admin/api/reminders` → `{open: [...], recent: [...]}` (open includes paused), `POST /admin/api/reminders` (create),
`PUT /admin/api/reminders/{id}` (edit / reschedule), `POST /admin/api/reminders/{id}/pause|resume|skip` and
`GET /admin/api/reminders/events?after=<ms>` (the outcomes after a cursor, §Changelog 1.6),
`POST /admin/api/reminders/clear-history` (every finished reminder, §Changelog 1.14) and
`DELETE /admin/api/reminders/{id}` (see [api-reference](../api-reference.md#reminders-api)). The Settings page edits
`reminders` through `PUT /admin/api/config`; the Overview page summarises the list and the Reminders page manages it.

Goals: `GET /admin/api/goals` → `{items}` (what waits on the owner first; 503 while the service is off), `POST /admin/api/goals` (`{workspace, title?, outcome, success_check?, constraints?, check_every_hours?, days?}` → 201; the tools are the workspace's unattended offers, never sent by the screen), `GET /admin/api/goals/{id}` (with the journal), `POST /admin/api/goals/{id}/pause|resume|abandon|confirm|reopen|approve|dismiss` and `POST …/steer` (`{text}`, at most 500 characters).

## 5. Error handling

Tool errors are returned to the model as errors (the reminder was not saved). A failed store or loop iteration is logged
and retried on the next wake; the loop exits only when its context is cancelled. If the database or connector registry is
unavailable at start-up, reminders are disabled and everything else runs.
