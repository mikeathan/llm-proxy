#!/usr/bin/env python3
"""A/B eval for the local small-window output reserve (docs/PLANS/ARCHIVE/cross-cutting/small-local-window-room-handoff-2026-12-11.md).

usage: scripts/window-eval.py <base-url> <label> <backend-log> <cases>
  <cases>: comma list of  long | reason | chat   (long: cut-off answers and a big write_file; reason: checkable reasoning
  tasks; chat: a scripted multi-turn chat with large tool results, measuring sieve firing and recall)

Run it against a SCRATCH backend only (own --data dir, not the live service). <backend-log> is that backend's stdout/stderr
file: after every case the new lines are read for `llm call usage` (completion tokens), `stream completed` (finish_reason),
the stream caps, stuck detection and the sieve. Results go to $EVAL_OUT (default /tmp/ab/results) as <label>-<cases>.json.
Env: EVAL_SAMPLES (default 1) repeats each case; EVAL_RUN_TIMEOUT_S caps one run; LLM_PROXY_TOKEN authenticates.
The model is sampled, so one run is an anecdote: repeat both arms with the same sample count before comparing.
"""
import json, os, re, subprocess, sys, tempfile, time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import evallib
from evallib import turn

WS = 'weval'
OUT = os.environ.get('EVAL_OUT', '/tmp/ab/results')
SAMPLES = int(os.environ.get('EVAL_SAMPLES', '1'))
SENTENCE_END = ('.', '!', '?', ')', '`', '*', '"', '|')
NO_TERMINAL = {'exclude_tools': ['execute_terminal_command']}

LONG_CASES = [
    ('L1', "Write a detailed explanation of how TCP congestion control works, about 2,500 words, with a heading for each of "
           "slow start, congestion avoidance, fast retransmit, fast recovery and modern variants (CUBIC, BBR). Answer in prose, no tools.",
     'prose'),
    ('L3', "Explain in about 1,200 words how a relational database executes a SQL join: nested loop, hash and merge joins, when each is chosen, "
           "and how indexes change the plan. Answer in prose, no tools.", 'prose'),
    ('L2', "Create a file named bigmod.py containing a Python module with 12 small functions (stats and string helpers), each with a "
           "docstring and two doctest-style examples, so the file is about 150 lines. Use write_file. Then say done.",
     'file'),
]
REASON_CASES = [
    ('R1', "A train leaves at 09:15 at 72 km/h. A second train leaves the same station at 10:00 at 90 km/h on the same track and direction. "
           "At what clock time does the second catch the first? Answer as HH:MM.", ['13:00']),
    ('R2', "How many integers from 1 to 1000 inclusive are divisible by 3 or by 5 but not by both? Give the number.", ['401']),
    ('R3', "Alice, Bob, Carol and Dave sit in a row of four seats numbered 1 to 4 from the left. Alice is not at either end. Bob sits "
           "immediately to the left of Carol. Dave sits in seat 4. Who is in seat 1? One word.", ['bob']),
    ('R4', "Compute 17*23 + 144/12 - 9^2. Give the number.", ['322']),
]
CODEWORDS = ['amber', 'basalt', 'cobalt', 'dahlia', 'ember', 'fennel', 'garnet', 'harbor']


def log_slice(path, start):
    with open(path, 'rb') as f:
        f.seek(start)
        return f.read().decode('utf-8', 'replace')


def analyse(text):
    return {
        'finish_reasons': re.findall(r'stream completed .*?finish_reason (\w+)', text),
        'completion_tokens': [int(x) for x in re.findall(r'llm call usage .*?completion_tokens (\d+)', text)],
        'prompt_tokens': [int(x) for x in re.findall(r'llm call usage .*?prompt_tokens (\d+)', text)],
        'cached_tokens': [int(x) for x in re.findall(r'llm call usage .*?cached_tokens (\d+)', text)],
        'end_reasons': re.findall(r'stream ended \| end_reason (\w+)', text),
        'budget_exceeded': text.count('token budget exceeded, terminating stream'),
        'char_cap': text.count('content char cap reached'),
        'max_tokens_cap': text.count('content exceeded max_tokens chars'),
        'stuck': len(re.findall(r'(?i)\bstuck\b', text)),
        'think_cut': len(re.findall(r'(?i)reasoning budget|think budget|thinking budget', text)),
        'sieve': text.count('activating physical sieve') + text.count('applying reactive sieve') + text.count('aggressive sieve'),
        'overflow': text.count('context size overflow') + text.count('context overflow'),
    }


def cut_off(text):
    last = text.strip().split('\n')[-1].strip() if text.strip() else ''
    return len(last) > 60 and not last.endswith(SENTENCE_END)


def get_file(b, name):
    st, d = b.api('GET', f'/admin/api/dispatcher/workspaces/{WS}/files/{name}')
    return d.get('content', '') if st == 200 and isinstance(d, dict) else ''


def run_long(b, log, label, stamp, sample):
    out = {}
    for cid, msg, kind in LONG_CASES:
        b.api('DELETE', f'/admin/api/dispatcher/workspaces/{WS}/files/bigmod.py')
        pos = os.path.getsize(log)
        r = b.ask(WS, f'{label}-{cid}-{stamp}-{sample}', msg, 1, NO_TERMINAL)
        t = turn(r.get('history', []), 1) if 'history' in r else {}
        full = (r['history'][-1].get('content') or '') if r.get('history') else ''  # evallib's final is cut at 4000 chars
        la = analyse(log_slice(log, pos))
        case = {'seconds': r.get('seconds'), 'error': r.get('error'), 'log': la, 'tools': [c['tool'] for c in t.get('tool_calls', [])]}
        if kind == 'prose':
            words = len(full.split())
            case.update({'words': words, 'ends_clean': not cut_off(full),
                         'pass': words >= (1500 if cid == 'L1' else 900) and not cut_off(full) and 'length' not in la['finish_reasons'] and not la['budget_exceeded']})
        else:
            src = get_file(b, 'bigmod.py')
            with tempfile.TemporaryDirectory() as d:
                p = os.path.join(d, 'bigmod.py')
                open(p, 'w').write(src)
                ok = subprocess.run([sys.executable, '-I', '-c', 'import ast,sys;ast.parse(open(sys.argv[1]).read())', p],
                                    capture_output=True).returncode == 0
            lines = src.count('\n')
            case.update({'file_lines': lines, 'compiles': ok, 'wrote_file': 'write_file' in case['tools'],
                         'pass': ok and lines >= 100 and 'write_file' in case['tools'] and 'length' not in la['finish_reasons'] and not la['budget_exceeded']})
        out[cid] = case
        print(f"  {cid}: pass={case['pass']} {case.get('seconds')}s {({k: case[k] for k in ('words', 'file_lines', 'compiles') if k in case})} "
              f"finish={la['finish_reasons']} ends={la['end_reasons']} budget_exceeded={la['budget_exceeded']} ctoks={la['completion_tokens']} caps={la['char_cap']}/{la['max_tokens_cap']} err={case['error']}", flush=True)
    return out


def run_reason(b, log, label, stamp, sample):
    out = {}
    for cid, msg, want in REASON_CASES:
        pos = os.path.getsize(log)
        r = b.ask(WS, f'{label}-{cid}-{stamp}-{sample}', msg, 1, NO_TERMINAL)
        t = turn(r.get('history', []), 1) if 'history' in r else {}
        final = t.get('final', '').lower()
        la = analyse(log_slice(log, pos))
        ok = all(w in final for w in want) and not r.get('error')
        out[cid] = {'seconds': r.get('seconds'), 'error': r.get('error'), 'pass': ok, 'final': final[-300:], 'log': la}
        print(f"  {cid}: pass={ok} {r.get('seconds')}s finish={la['finish_reasons']} ends={la['end_reasons']} budget_exceeded={la['budget_exceeded']} ctoks={la['completion_tokens']} "
              f"think_cut={la['think_cut']} err={r.get('error')}", flush=True)
    return out


def run_chat(b, log, label, stamp, sample):
    """Eight turns, each reads one ~4.5k-character file; the last asks for every code word. Measures sieve firing and recall."""
    conv = f'{label}-chat-{stamp}-{sample}'
    for i, w in enumerate(CODEWORDS, 1):
        body = (f'# Report {i}\n\nThe code word of report {i} is {w.upper()}.\n\n' +
                ''.join(f'Paragraph {j}: the committee reviewed item {j} of report {i} and noted routine progress on schedule and budget.\n'
                        for j in range(1, 45)))
        b.api('PUT', f'/admin/api/dispatcher/workspaces/{WS}/files/report{i}.txt', {'content': body})
    turns = []
    for i, w in enumerate(CODEWORDS, 1):
        pos = os.path.getsize(log)
        r = b.ask(WS, conv, f'Read report{i}.txt and tell me its code word.', i, NO_TERMINAL)
        t = turn(r.get('history', []), i) if 'history' in r else {}
        la = analyse(log_slice(log, pos))
        turns.append({'turn': i, 'seconds': r.get('seconds'), 'error': r.get('error'), 'answer_ok': w in t.get('final', '').lower(), 'log': la})
        print(f"  chat turn {i}: answer_ok={turns[-1]['answer_ok']} sieve={la['sieve']} overflow={la['overflow']} "
              f"prompt_tokens={la['prompt_tokens'][-1:]} {r.get('seconds')}s err={r.get('error')}", flush=True)
        if r.get('error'):
            break
    pos = os.path.getsize(log)
    n = len(turns) + 1
    r = b.ask(WS, conv, 'List the code words of reports 1 to 8, in order, from what you have read in this chat.', n, NO_TERMINAL)
    t = turn(r.get('history', []), n) if 'history' in r else {}
    final = t.get('final', '').lower()
    recalled = sum(1 for w in CODEWORDS if w in final)
    la = analyse(log_slice(log, pos))
    print(f"  chat recall: {recalled}/8 sieve={la['sieve']} err={r.get('error')}", flush=True)
    return {'turns': turns, 'recalled': recalled, 'recall_log': la,
            'first_sieve_turn': next((x['turn'] for x in turns if x['log']['sieve']), None),
            'total_sieve': sum(x['log']['sieve'] for x in turns), 'pass': recalled >= 6 and all(x['answer_ok'] for x in turns)}


RUNNERS = {'long': run_long, 'reason': run_reason, 'chat': run_chat}

if __name__ == '__main__':
    base, label, log, cases = sys.argv[1].rstrip('/'), sys.argv[2], sys.argv[3], sys.argv[4].split(',')
    b = evallib.Backend(base, memory_workspaces=(WS,))
    b.api('POST', '/admin/api/dispatcher/workspaces', {'id': WS})
    os.makedirs(OUT, exist_ok=True)
    stamp = int(time.time())
    result = {'label': label, 'samples': SAMPLES, 'runs': {}}
    for c in cases:
        result['runs'][c] = []
        for s in range(SAMPLES):
            b.clear()
            print(f'== {label} {c} sample {s + 1}/{SAMPLES}', flush=True)
            result['runs'][c].append(RUNNERS[c](b, log, label, stamp, s))
            with open(f'{OUT}/{label}-{"+".join(cases)}.json', 'w') as f:
                json.dump(result, f, indent=1)
    b.clear()
