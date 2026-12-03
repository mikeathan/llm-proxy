---
id: ADR-0100
title: Next steps follow the owner's services, a source draft adds reads, and a panel card starts as wide as what it shows
status: proposed
date: 2026-12-03
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0100: Next steps follow the owner's services, a source draft adds reads, and a panel card starts as wide as what it shows

## Context
On 2026-12-03 (vertex, v0.159.0) the owner asked three things.
- After a chat that used an MCP server or an HTTP source, no next steps came. ADR-0095 offers steps only after the core's capability
  tools (`toolTopics`), and a service's tools are named at run time (`source__<name>`, `mcp__<server>__<tool>`).
- "List all movies in jellyfin" (conv_20261203073509) failed. The source had reads `items`, `mediafolders`, `system-info` and `views`, and
  none lists movies. The model then tried `fetch_url` on the LAN address (401), and told the owner the source "doesn't support
  authentication", which is wrong: the reads it made sent the key. A redraft that only adds a read would also have dropped the saved reads,
  because `propose_source` returned the draft as it was and the form opens filled with it.
- A panel card of one Nodeherder reading was placed at 6 of 12 columns, much wider than the reading. The width control already existed
  under Edit (ADR-0065); the start width was a fixed 6.

## Decision
1. **Steps after a service.** A tool that ran and is none of the core's capability tools makes the chat look up the owner's ready services
   (`ConversationDeps.StepServices`, from the Agents stack's `ServiceSource`). Each service, as `models.StepService`, has a kind, the saved
   name, the tools it offers, a source's saved read names, and whether a panel can read it. A tool of one of them is about
   `topicServices`. The actions are:
   - `source_read(service, read)`: a saved read not made in this chat. The read the call asked for is noted from its arguments
     (`Run.NoteCall`), so the read just made is never offered.
   - `source_new_read(service)`, when `propose_source` is offered.
   - `service_panel(service)`, when `propose_panel` is offered and a panel can read the service.
   - `mcp_more(service)`.
   A chip names only saved names the model was shown, and each is checked again against the rule names are saved under
   (`^[a-z][a-z0-9-]{0,23}$`). A read's own words, a tool's description and the server's tool names never reach a chip. The draft tools'
   names live in the SDK (`stacksdk.ProposePanelTool`, `ProposeSourceTool`), so the core and the stack share one name.
2. **A source draft for a saved source adds reads.** When `propose_source` names a saved source at the same scheme and host, its reads are
   added to the saved ones, and a read of the same name is replaced in its place. The saved words, switch and sign-in kind and header are
   kept (`Source.WithDraft`). The sealed key is never copied into a draft; saving keeps it for the same host, as before. A draft for another
   scheme or host is taken as it is, with no sign-in, so a key never follows a draft to a new host, and its answer says the saved reads and
   sign-in are not kept. Reads that would take a saved source past 16 are refused with what to do.
3. **The source tool's words.** It names the base address with its scheme, so a redraft names the same service. Before its list of reads, which the 1,024-byte bound may cut, the tool says the owner's sign-in is sent with
   every read. It says that when no read answers, the model names the missing read and offers `propose_source`, and never reaches the
   address another way, such as `fetch_url`.
4. **A panel card's start width** comes from what it shows (`panelCardCols`). One reading gets 3 columns, two get 4, up to four get 6, and
   more get 8; buttons count as one reading. A list, chart or table gets 6, and a table of more than 3 columns gets 8. A narrow card
   (under 300 px) keeps its footer to one line, with Refresh and Settings as named icons. The owner's own width under Edit is never changed:
   cards already placed keep theirs.

## Consequences
- A chat that used a service may make one more model call at its end, as ADR-0095 already does for the core's tools.
- A redraft can no longer remove a read or change the sign-in. The owner does that in the form.
- A service whose name does not match the saving rule offers no step. Today none can be saved that way.

## Alternatives considered
- **Free resize by dragging a card's edge.** Rejected: the grid is twelve columns with content height (ADR-0065), and Edit already offers
  the widths. Dragging would add a second way to do one job.
- **Measuring a card's content to set its width.** Rejected: the width would change as a reading's text changes, and the layout would move
  under the owner.
- **Reads that take a value from the model (a search term, a folder id).** Still refused (ADR-0098): the model would choose what reaches
  the owner's server with their key.
- **A step per MCP tool ("Use query_device").** Rejected: the tool name is the server's text, not the owner's.

## Links
- Amends [ADR-0095](ADR-0095-next-steps-are-picked-by-the-model-from-typed-facts-and-written-by-code.md) (topics) and
  [ADR-0098](ADR-0098-an-http-source-is-a-service-with-named-reads.md) (`propose_source`)
- SPEC-003 2.104 · SPEC-008 2.4 · learnings: [mcp](../learnings/mcp.md), [admin-ui](../learnings/admin-ui.md)
