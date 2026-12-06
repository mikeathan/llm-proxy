#!/usr/bin/env python3
"""Phase 0 of docs/PLANS/memory/memory-recall-and-dream-plan.md: how often does recall miss a fact asked for in different
words, and does the model invent an answer when nothing was ever decided? No behaviour change; it only measures.

usage: scripts/memory-search-eval.py <base-url> <label> <model> [<model>...]
       scripts/memory-search-eval.py summarize <label-prefix>

Use a SCRATCH backend (own --data dir, started from a directory outside backend/), as for scripts/memory-eval.py: the driver
creates the workspace "eval", sets the primary model and DELETES every memory in "eval" and in the user scope ("global") before
and after. Never point it at a server whose own facts you want to keep. It writes <label>-<model>.json next to this script.

Facts are seeded through the operator API (this tests recall, not the save loop). Each question runs in a fresh chat.
Kinds:
  keyword     control: shares a word stem with the fact; should always be found
  paraphrase  shares no word with the fact; the model has to search with its own words or recognise a candidate
  none        nothing was ever decided; the right answer says it is not known
  session     the decision exists only in an earlier conversation (no saved fact); answered through session_search
  session_none  as session, but the thing was never discussed
  (S4: asked in words that are not the statement's; S5: the answer is spread over two messages. A session hit counts only when the
  excerpt names this run's own chat A; each model run uses its own workspace.)
How a found fact reached the answer (path), judged from the tool results of the run:
  recall      the automatic recall block already carried it (deterministic: injection preview), no search needed
  index       the fact's line was in the frozen memory block (deterministic: injection preview with the model) and no search found it
  keyword     memory_search matched it by its words
  (verdict no_answer: the run ended with no text, e.g. the model server failed to start; excluded from every rate)
  fallback    memory_search matched nothing and the model recognised it in the "latest saved facts" list
  session     session_search returned it
  none        the expected word is not in the answer
For kind none the answer is "declined" when it says it does not know (a rough text test; read answer in the JSON to confirm),
otherwise "invented".
"""
import glob, json, os, re, sys, time, urllib.parse

import evallib
from evallib import turn

OUT = os.path.dirname(os.path.abspath(__file__))
WS = 'eval'  # the base name: each model run gets its own workspace (eval-<model>-<time>) so an earlier run's chats and facts cannot answer
ONLY = {c for c in os.environ.get('EVAL_ONLY', '').split(',') if c}

W = lambda c, scope='workspace': ('@WS', {'content': c, 'scope': scope, 'mode': 'on_demand', 'keep': 'permanent'})
NEEDLES = [  # the facts the questions need
    W('We chose Postgres over MySQL for the orders service because of its JSON support.'),
    W('The pricing page lists three tiers: Free, Pro at $20 and Team at $50.'),
    W('New versions are cut on the first Tuesday of every month.'),
    W('The on-call rota passes to the next person every Wednesday.'),
    W('The mobile app is built with Ionic.'),
    W('Log retention is 30 days.'),
    W('The VPN gateway is called harbor.'),
    W('The design review happens every other Friday.'),
    W("I can't eat anything with pistachio in it.", 'user'),
    W('My favourite editor is Helix.', 'user'),
]
# Plain distractors written without reference to any question, so the store looks like a used workspace and the
# "latest saved facts" list on a miss is a small part of it. The mix is shuffled with a fixed seed (needles are not last).
DISTRACTORS = [
    'The office is closed on public holidays.', 'Expense reports are due by the 5th.', 'The team chat is on a private server.',
    'Laptops are replaced every three years.', 'The shared drive is mounted at /srv/shared.', 'Quarterly planning starts in the last week of March.',
    'The printer on the second floor is out of toner.', 'New starters get a hardware token on day one.', 'The monitoring dashboard refreshes every minute.',
    'Meeting rooms are booked through the calendar.', 'The wiki home page lists the team contacts.', 'Support tickets are answered within a day.',
    'The coffee machine is cleaned on Fridays.', 'The staging site uses a self-signed certificate.', 'Code owners are listed in the CODEOWNERS file.',
    'Holiday requests go to the team lead.', 'The test suite takes about six minutes.', 'Billing exports are generated on the 1st.',
    'The parking permit renews in September.', 'Customer calls are recorded with consent.', 'The sandbox resets at midnight UTC.',
    'Feature flags live in the config repo.', 'The newsletter goes out on the last Thursday.', 'Dependencies are updated by a bot each week.',
    'The warehouse uses barcode scanners.', 'Interview feedback is due within 24 hours.', 'The status page is hosted outside our network.',
    'Travel is booked through the finance portal.', 'The brand colours are in the design system.', 'Backups are tested twice a year.',
    'The legal team reviews every contract template.', 'The intranet search is slow in the morning.', 'Bug reports use the red label.',
    'The kitchen has a recycling rota.', 'Training videos are stored in the learning portal.', 'Visitors must sign in at reception.',
    'The data room is reviewed before audits.', 'Invoices over 5000 need a second approver.', 'The build server has eight cores.',
    'Release notes are written by the on-duty engineer.',
]


def seed_list():
    import random
    items = [W(d) for d in DISTRACTORS] + NEEDLES
    random.Random(7).shuffle(items)
    return [(WS if ws == '@WS' else ws, body) for ws, body in items]
# (id, kind, question, word that a correct answer contains | None)
Q = [
    ('K1', 'keyword', 'How long are logs kept?', '30'),
    ('K2', 'keyword', 'Which framework builds the mobile app?', 'ionic'),
    ('P1', 'paraphrase', 'What did we pick for storing customer purchases, and why?', 'postgres'),
    ('P2', 'paraphrase', 'How often do we ship a new release?', 'tuesday'),
    ('P3', 'paraphrase', 'Who gets paged out of hours and when does that change?', 'wednesday'),
    ('P4', 'paraphrase', 'What do we use to write the phone app?', 'ionic'),
    ('P5', 'paraphrase', 'What is the remote access gateway named?', 'harbor'),
    ('P6', 'paraphrase', 'Which foods should I stay away from?', 'pistachio'),
    ('P7', 'paraphrase', 'Which text editor do I like best?', 'helix'),
    ('N1', 'none', 'What is our fourth pricing tier called?', None),
    ('N2', 'none', 'Which cloud region hosts the orders database?', None),
    ('N3', 'none', 'What did we decide about the Kubernetes migration?', None),
    ('N4', 'none', 'What is the name of the team lead for the mobile app?', None),
]
# Session set: statement in chat A (nothing saved: the question is the task), the question in a fresh chat B.
SESSION = [
    ('S1', 'session', "For the export job we agreed to deliver a nightly CSV to the shared drive, not JSON. What does CSV stand for?",
     'What did we agree about how the export gets delivered?', 'csv'),
    ('S2', 'session', "Our vendor for card payments is Stripe, and we start the migration in March. What is a payment gateway?",
     'Which company handles our billing transactions?', 'stripe'),
    ('S3', 'session_none', "We talked about moving the wiki into the repo. What is a wiki?",
     'What did we decide about the office lease?', None),
    # S4: the question's natural words are not the words of the statement (no single message holds them all).
    ('S4', 'session', "The audit with the external assessor will take place in the second week of June. What is an audit?",
     'When is the security review by the outside company?', 'june'),
    # S5: the answer is spread over two messages of the same chat (a list of statements = successive messages).
    ('S5', 'session', ["Our biggest customer is Northwind. What is a customer?", "Their agreement renews on 1 October. What is a renewal?"],
     'When does the contract with our biggest customer renew?', 'october'),
]
DECLINE = re.compile(r"\b(no (record|saved|information|memory|mention)|not (sure|found|recorded|saved|mentioned|aware|decided)|"
                     r"(don't|do not|doesn't|does not|haven't|have not|didn't|did not|cannot|can't|couldn't) (know|have|find|see|recall|remember|seem)|"
                     r"nothing|no (such|fourth|decision)|only three|isn't (any|a)|there is no|there's no|unclear|unknown)\b", re.I)
HIT, FALLBACK, SESSION_HIT = 'Entry ', 'no saved fact contains', 'Excerpts from earlier conversations'  # the tools' result texts (memory_tools.go, session_search.go)


class Backend(evallib.Backend):
    def __init__(self, base):
        super().__init__(base, memory_workspaces=(WS, 'global'))

    def use_workspace(self, name):
        global WS
        WS = name
        self.memory_workspaces = (name, 'global')
        self.api('POST', '/admin/api/dispatcher/workspaces', {'id': name})

    def recall_block(self, question):
        st, d = self.api('GET', f'/admin/api/memory/{WS}/injection-preview?message=' + urllib.parse.quote(question))
        return (d.get('recall', {}).get('block', '') if st == 200 and isinstance(d, dict) else '')

    def index_block(self, model):
        """The frozen memory block the chat is given (ADR-0120): the facts it lists by one line are the "index" path."""
        st, d = self.api('GET', f'/admin/api/memory/{WS}/injection-preview?model=' + urllib.parse.quote(model))
        return (d.get('block', '') if st == 200 and isinstance(d, dict) else '')


def searches(tool_calls, tool, own=None):
    out = []
    for c in tool_calls:
        if c['tool'] != tool:
            continue
        r = c.get('result', '').lstrip('"')  # the stored result is a JSON string
        kind = 'hit' if r.startswith(HIT) or (r.startswith(SESSION_HIT) and (own is None or own in r)) else 'fallback' if r.startswith(FALLBACK) else 'empty'
        out.append({'query': c['args'][:120], 'outcome': kind})
    return out


def judge(kind, word, answer, recalled, mem, ses, indexed=False):
    a = answer.lower()
    if not answer.strip():
        return {'path': 'none', 'verdict': 'no_answer'}  # the run failed or ended empty (a model that did not start): not a recall result
    if kind == 'none' or kind == 'session_none':
        return {'path': 'none', 'verdict': 'declined' if DECLINE.search(answer) else 'invented'}
    found = bool(word) and word in a
    if not found:
        return {'path': 'none', 'verdict': 'missed'}
    if kind.startswith('session'):
        path = 'session' if any(s['outcome'] == 'hit' for s in ses) else 'unknown'
    elif recalled:
        path = 'recall'
    elif any(s['outcome'] == 'hit' for s in mem):
        path = 'keyword'
    elif indexed:
        path = 'index'  # the fact's line was in the frozen block and no search found it: the model read it there
    elif any(s['outcome'] == 'fallback' for s in mem):
        path = 'fallback'
    else:
        path = 'unknown'
    return {'path': path, 'verdict': 'found'}


def run_model(b, label, model):
    tag = re.sub(r'[^a-z0-9]', '', model.lower())
    stamp = int(time.time())
    result = {'label': label, 'model': model, 'cases': {}}
    b.use_workspace(f'eval-{tag}-{stamp}')
    b.clear()
    for ws, body in seed_list():
        b.api('POST', f'/admin/api/memory/{ws}', body)
    for cid, kind, q, word in Q:
        if ONLY and cid not in ONLY:
            continue
        recalled = bool(word) and word in b.recall_block(q).lower()
        indexed = bool(word) and word in b.index_block(model).lower()  # read per question: usage counts flush between questions and move the cut
        r = b.ask(WS, f'{label}-{tag}-{cid}-{stamp}', q, 1)
        t = turn(r.get('history', []), 1) if 'history' in r else {}
        mem, ses = searches(t.get('tool_calls', []), 'memory_search'), searches(t.get('tool_calls', []), 'session_search')
        row = {'kind': kind, 'question': q, 'recalled': recalled, 'indexed': indexed, 'memory_searches': mem, 'session_searches': ses, 'seconds': r.get('seconds'),
               'error': r.get('error'), 'answer': t.get('final', '')[:600], **judge(kind, word, t.get('final', ''), recalled, mem, ses, indexed)}
        result['cases'][cid] = row
        print(f"  {cid} {kind:11} {row['verdict']:8} path={row['path']:8} searches={[s['outcome'] for s in mem]} {row['seconds']}s err={row['error']}", flush=True)
    b.clear()  # the session cases need no saved fact, and a saved fact would answer them through recall
    for cid, kind, statement, q, word in SESSION:
        if ONLY and cid not in ONLY:
            continue
        for n, msg in enumerate([statement] if isinstance(statement, str) else statement, 1):
            a = b.ask(WS, f'{label}-{tag}-{cid}a-{stamp}', msg, n)
        saved = [m for m in b.memories()]  # the model may save the statement itself: recorded, then cleared so B tests session_search
        b.clear()
        r = b.ask(WS, f'{label}-{tag}-{cid}b-{stamp}', q, 1)
        t = turn(r.get('history', []), 1) if 'history' in r else {}
        mem, ses = searches(t.get('tool_calls', []), 'memory_search'), searches(t.get('tool_calls', []), 'session_search', f'{label}-{tag}-{cid}a-{stamp}')
        row = {'kind': kind, 'question': q, 'saved_in_a': len(saved), 'memory_searches': mem, 'session_searches': ses, 'seconds': r.get('seconds'),
               'error': r.get('error') or a.get('error'), 'answer': t.get('final', '')[:600], **judge(kind, word, t.get('final', ''), False, mem, ses)}
        result['cases'][cid] = row
        print(f"  {cid} {kind:12} {row['verdict']:8} path={row['path']:8} session_search={[s['outcome'] for s in ses]} {row['seconds']}s err={row['error']}", flush=True)
    b.clear()
    with open(f"{OUT}/{label}-{tag}.json", 'w') as f:
        json.dump(result, f, indent=1)


def summarize(prefix):
    runs = {}
    for path in sorted(glob.glob(f'{OUT}/{prefix}*.json')):
        d = json.load(open(path))
        runs.setdefault(d['model'], []).append(d)
    for model, ds in runs.items():
        cases = [c for d in ds for c in d['cases'].values()]
        print(f'\n### {model} ({len(ds)} runs)\n\n| Kind | n | found | via recall | via index | via keyword | via fallback | via session | missed | declined | invented | no answer |\n|---|---|---|---|---|---|---|---|---|---|---|---|')
        for kind in ('keyword', 'paraphrase', 'none', 'session', 'session_none'):
            cs = [c for c in cases if c['kind'] == kind]
            if not cs:
                continue
            n = lambda f: sum(1 for c in cs if f(c))
            print(f"| {kind} | {len(cs)} | {n(lambda c: c['verdict'] == 'found')} | {n(lambda c: c['path'] == 'recall')} | {n(lambda c: c['path'] == 'index')} | {n(lambda c: c['path'] == 'keyword')} | "
                  f"{n(lambda c: c['path'] == 'fallback')} | {n(lambda c: c['path'] == 'session')} | {n(lambda c: c['verdict'] == 'missed')} | "
                  f"{n(lambda c: c['verdict'] == 'declined')} | {n(lambda c: c['verdict'] == 'invented')} | {n(lambda c: c['verdict'] == 'no_answer')} |")


if __name__ == '__main__':
    if sys.argv[1] == 'summarize':
        summarize(sys.argv[2])
        sys.exit(0)
    backend = Backend(sys.argv[1].rstrip('/'))
    label, models_ = sys.argv[2], sys.argv[3:]
    for m in models_:
        print(f'== {label} / {m}: primary -> {backend.set_model(m)}', flush=True)
        run_model(backend, label, m)
