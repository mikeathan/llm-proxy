---
id: ADR-0177
title: A draft that says what it wants makes a card, and a run never ends on a card that is not there
status: accepted
date: 2026-12-23
subsystems: [mcp, agent-loop, tool-registry]
supersedes:
superseded_by:
---

# ADR-0177: A draft that says what it wants makes a card, and a run never ends on a card that is not there

## Context
"Make a dashboard panel with today's weather" went in circles again (`conv_20261223201436`, LFM2.5 24B, v0.208.8x): six refused drafts, a tour of the MCP tools, then "created and added to your dashboard" with no card at all. The chat's request, replayed,
showed four causes, none of which was that the model did not know the weather tool:

1. **The service sent the arguments of `propose_panel` in an order nobody had tested.** The schema's author puts `tool` second. `convertDynamic` sorted the names, required ones first and the rest by the alphabet, so `actions, args, choices, every, items …` came before `tool`.
   A small model fills arguments in the order it reads them. With the author's order 4 of 4 replays named the tool; with the service's order 0 of 3.
2. **`TestPanelEval` sent the author's schema**, so it measured a request the service never makes. That is why earlier fixes passed it and failed on the real chat.
3. The handler refused drafts whose meaning was plain: a button named "Refresh" on a panel that refreshes itself, `"-key"` copied from our own example, the tool named only inside a button or a section.
4. Nothing compared what the run had made with what the model said it had made.

## Decision
- **A schema's own order is kept**: the required arguments first, then the rest as the author wrote them (`models.OrderedSchema`). An MCP server's schema has lost its order by the time we hold it, so there the rest stays by name. The order is part of a tool's contract: what must be filled in comes first.
- **An eval sends what the service sends.** The panel and script evals take their tools from the same conversion as a chat.
- **What cannot mean anything is left out and said; what could mean something else is refused** (`stacks/agents/propose_settle.go`): a button that only reads what the panel reads, a sort by the placeholder `key` or by a direction alone, a sort of an answer with no
  list. One tool named anywhere in the call is the panel's tool, if it only reads. Sections that read several tools are answered with the ready `propose_board` call.
- **Whether a card was made is read from the tools' results, never from the model's words** (`draft_outcome.go`). A web chat run that tried to draft and made nothing is told so once; if it still ends so, the service adds its own line under the answer.
- **A panel that the owner's words name does not need the model** (amended the same day; the owner asked why an answer cannot be relied on, and to feed the model what it lacks or ask). In a web chat, a message that orders a new panel or board (`panel_request.go`, or a `/panel` run)
  goes first to `propose_panel` as a call of the code (`draft_finish.go`), with the owner's own words (`owner_request`), their answers to our questions since (`owner_answers`) and no layout. The stack compares the words with the names of what a panel can read here (`propose_owner.go`):
  - the words name whole things or their values and nothing else: the card is made in the simple form, and says what it was made from;
  - they name nothing ("make me a dashboard panel"), or fit several things alike: a question with buttons;
  - anything else is the model's, which starts with what fits, each with the call that shows it.
- **What the owner's saved panels show has a name too.** "The garden humidity" is the title of a saved piece, and no tool of the server is called that, so every titled piece of a saved panel is a thing the words can name (`savedPieces`). A core read goes before a source or a server's tool of the same name.
  What only a source kept for panels has (ADR-0146) is said to be kept for panels, since "not found" would be false.
- **Less of a card that the words made is made from the same words.** "Show only the temperature and the rain chance", right after such a card, is sent as `owner_change` with the words behind the card. It is a card where every word is a value of that one thing, unless the owner has added that very
  panel since and may mean it; otherwise the model's.
- **The code finishes what the model cannot.** After two refused drafts, a stopped tool, four calls of other tools in a row that bring nothing new (an error, or an answer that was there already but for the words that were asked with), or any end of the run without a card (an answer, a loop, the step limit, a failed model), the same call is made once more, and then acts on less: one thing that fits is drafted and the card names the words it does not cover; several or none are a question;
  a value that the tool needs is asked for. So the run ends on a card, on a question, or on our line that nothing was drafted, and none of the three depends on the model.
- **What the model found is used even where it cannot draft it.** The last call of the code carries the calls that told the model something new (`owner_seen`). The latest one whose answer holds every word the owner named becomes the panel (`foundInChat`), if its tool only reads: marked so by its server, or named as a read
  (`query_`, `list_`, `get_`, `read_`), since many servers mark nothing.
- **A server's error is no reading** (`isServerError`): "unknown device attic" became a card titled "Attic Humidity" that showed those words. It is refused each time, with the way to the right name.
- **What a saved panel shows is used only where the words name nothing else**: asked for the attic's humidity, the owner is asked, with the garden's as a choice. A drafting tool that the run has closed and the model still calls ends the model's tries too.
- **Whether a run was to make a panel** is read from the owner's message and the calls of the model, never from its answer. An answer to our question that names nothing is left to the model, since the owner may have gone on to something else.
- **Under a model's answer about its own panel the service says that the panel is on its card**, since a model says "it is on your dashboard" about one time in five.
- **A drafted panel is not kept as a memory** unless the owner asked to remember it (`savesDraftAsFact`): a note asking the model not to did not stop it.
- **Arguments that a core read or a source does not have are left out and said**, and the values they name are what is shown: "only the temperature" was written as `args.readings`, ignored, and answered with a panel of everything.
- **Pieces that only name values** (`{"tool":"weather","path":"temperature"}`, where the answer has it under `hours[0]`) are read as `show`. They were refused with the right paths, and the draft after that showed everything.
- **A title does not promise what a core read does not have.** "Garden humidity" made of the weather is refused, with what to do instead (`unkeptTitle`); before, all of the weather was shown under that title. Where a title has other words ("Bedroom temperature"), the card says whose weather it is (`reallyShows`). For a source or a server's tool, whose values have names of their own, what is missing is said as before.
- **A title that says "total" gets the sum** (`addTotal`), first on the panel, where the draft shows one list with one number and that number's unit adds up (a size, energy, money). A year or a percentage is never summed.
- **A number with a unit that reads a value of every row is their sum** (`sumNotCount`): a number over a list is a count, so "Total size (GB)" was 5 GB for five libraries.
- **A sort by the placeholder goes by the one number in `show`** (`onlyNumber`); with two numbers it is left out and said, as before.
- **A value the model worked out itself is refused with the way to a script** (`msgWorkedOut`), where a script can be built.
- **A title has no date of today** (`propose_undated.go`): the panel is read again tomorrow.
- A card's result tells the model that the panel is not on the dashboard yet, and the card says the same to the owner.
- **What a chat had read is put together** (`propose_combined.go`), once the model has failed: the calls that answered are matched with the owner's words. Several that share the words out are one panel; two that fit alike (two bedrooms) are both shown;
  a share, a ratio or an average of them starts the script build, with a last message that says so (`prompts.ScriptBuilding`). Every word has to be in one of the calls, else the owner is asked; a list that only mentions the names is no reading.
- **A reading is not called a share or a ratio** (`unworkedTitle`): such a title over a plain reading is refused with the ready `propose_script_source` call. It is a pattern of English titles; "share price" is none, and a value the answer or a script calls a share passes. Nor is a percentage called an amount (`percentAsAmount`): a value whose own name ends in "percent" under a title or a unit of gigabytes, watts or degrees is refused.
- **Files, the terminal and the memory hold no panel** (`nothingForPanels`): four tries in a row there end the model's turn as four empty reads do, unless the owner's words are about files. A panel made only of a core read whose title names something else says on its card what it shows (`reallyShows`).
- **The weather is the saved place's** (`outright` in `propose_owner.go`; the owner's decision, 2026-12-24): "weather" or "forecast" means the weather connector, also where a server or a source has a tool called just that. Another one is read when the words name more of it ("the weather from nodeherder", "the garden weather").
  A value alone ("the temperature") that several have is still asked. For a question with no panel, a server's weather tool says in its description when it is the one (`weatherIsOurs`); that is a request to the model and no guarantee.
- **The model is told the numbers its card shows** (`numbersNow`), since it wrote figures of its own above a right card ("1,247 films, 2.8 TB" over 3 films and 29.1 GB). Texts of an answer are not repeated.
- **What is named by its whole title goes first** (`calledInFull`): "the garden temperature, rain sensor and weather alert" is the saved piece "Garden temperature" and the weather; before, the weather took the word "temperature" with it.
- **A reading of a core read is called what it is** (`propose_titles.go`): "Weather Alert" over the condition becomes "Conditions". A title is only judged where it has an English word of that read and one that belongs to neither it nor a list of common words; a name that a saved panel has for the same reading is the owner's.
  The card says each new name.
- **The card of a model's draft says what it reads** ("Read from jellyfin: films."), since only the owner can see that films are not their music library.
- **A piece of a drafting tool is left out and named on the card** (`dropDraftingPieces`): a model writes `"tool":"propose_panel"` for a value it found nowhere, and refusing it cost the readings that were right. A piece's own `show` is read (`readPieceShows`).
- **The title settles a sort that is half written** (`nameSort`, `endOfTitle`): "My biggest films by size" with `"sort":"desc"` or `"size"` is `-SizeGB`. "Newest" and "oldest" settle nothing, since an age and a year run opposite ways.
- **The model has three minutes** (`maxDraftingTime`): its own turns after the first, never a tool's or the owner's time. With no card the code then settles the panel as after two refusals; with two cards or more the run ends on them with our own line (`PanelAsLastDrafted`). A request with work in files has no such limit.
  The turn that is under way is not cut, so a run can take a little longer.
- **A right call in the wrong slot is taken** (`propose_misplaced.go`): a device's name where the tool goes, when it is also an argument's value and one reading tool alone takes those arguments; a whole script request inside a panel's draft. A name found nowhere else is refused as before.
  A call of the chat that gave nothing is read once more with only its plain texts, since a small model makes metrics up. A build that cannot start is told as that.
- **A model that never answered is reported as that** (`runSession.silent`): the code still makes the card where the words name one, but asks nothing, since "I could not find the tv socket" would hide that the model server was down.
- **An answer with only a status is no reading** (`holdsMore`).
- **A record that wraps its newest reading is shown as its value** (`panels/compose_newest.go`): the usual layout of `{"device", "property", "values": [{"time", "value"}]}` was "Status: ok" and a table of names.

## Consequences
- Every stack tool's arguments reach every model in that order. A new tool puts its deciding argument first.
- The added line is fixed text, so it holds for every model and language of the answer.
- A model can still word the end badly while a card is there ("now on your dashboard and will show up once you add it", 1 of 5). Our line under it and the card say how it is; we do not parse the model's sentences.

- The owner arguments are in no schema, so no model is told of them; one that copies them from the history gets the same card or question.
- This takes back part of the first version, which put the one tool that fits a title forward and never took it, "since the owner's garden has weather too". That holds for the model's title, and still does. The owner's words are different: what they name exactly goes first,
  what they name twice is asked, and the card says what was used.
- Matching is by words, in the language the sources are named in. A request in another language finds nothing and is answered with the list to choose from.
- An MCP tool that its server does not mark as read-only is offered as a choice and never called because words fit it.

## Alternatives considered
- **Ask the model again, with the matching source named.** It is one more try of what failed twice, and gives no guarantee.
- **Let the code draft every request first.** Words that ask for more than whole things or their values (a ranking, a chart, a join) need a model to lay them out.
- **Only finish after the model.** This was the first version. It gave the same card a minute later, after the model had made up what a vague request was to show.
- **More prompt text about the weather tool.** The tool was known; four earlier rounds of wording had not helped.
- **Create the panel without the owner's press.** Against ADR-0156: a panel calls its tools by itself, so the owner agrees to it.
- **Search the answer for claims of success.** No rule fits every model and language.

## Links
- SPEC-001 1.32, SPEC-008 2.55; ADR-0172, ADR-0173, ADR-0174; learnings `mcp.md` 2026-12-23.
