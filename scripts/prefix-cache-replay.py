#!/usr/bin/env python3
"""Replay two recorded chat requests against a SCRATCH llama-server and print how much of each prompt was reused.

Why: a model server reuses its prompt cache only for the leading bytes two requests share. On a hybrid model it reuses
a prefix only where it holds a checkpoint, so one early difference (a conversation id in the system prompt, 2026-12-11)
costs the whole prompt. docs/PLANS/cross-cutting/core-refinement-roadmap-2026-12-11.md has the measurement.

Usage: scripts/prefix-cache-replay.py <port> <label> <asis|noid> <dir>
  <dir> holds conv_A.req and conv_B.req: the `type=request` lines of two recordings (two different chats), read with
  GET /admin/api/recordings/content/<id>?type=request. Never point this at the live model server: it sends real
  requests and the eval overwrites that server's prompt cache. Start a second llama-server on another port.
Reading: cache_n is the prompt tokens the server reused; prompt_n the ones it processed; prompt_ms the time for those.
"""
import json,sys,time,urllib.request,re
port,label,mode=sys.argv[1],sys.argv[2],sys.argv[3]   # mode: asis | noid
S=sys.argv[4]
def load(c):
    return json.loads(open("%s/%s.req"%(S,c)).readline())  # first request of the recording
def prep(r):
    r=json.loads(json.dumps(r))
    if mode=="noid":
        s=r["messages"][0]["content"]
        s=re.sub(r"Conversation ID: \S+\nContext Version: [^\n]*\n","",s)
        r["messages"][0]["content"]=s
    return r
def send(r,name):
    body={"model":"x","messages":r["messages"],"tools":r["tools"],"max_tokens":8,"temperature":0,"stream":False,"cache_prompt":True}
    q=urllib.request.Request("http://127.0.0.1:%s/v1/chat/completions"%port,json.dumps(body).encode(),{"Content-Type":"application/json"})
    t=time.time(); d=json.load(urllib.request.urlopen(q,timeout=900)); el=time.time()-t
    tm=d.get("timings",{})
    print("%-30s %-16s %-6s cache_n=%-6s prompt_n=%-6s prompt_ms=%-7.0f"%(name,label,mode,tm.get("cache_n"),tm.get("prompt_n"),tm.get("prompt_ms",0)),flush=True)
A=prep(load("conv_A")); B=prep(load("conv_B"))
send(A,"A first chat (cold)"); send(B,"B new chat, other conv id"); send(A,"A again (id as in A)"); send(B,"B again")
