---
id: ADR-0187
title: An agent's shell cannot reach the service's own port, and can be held to the egress proxy
status: proposed
date: 2026-12-25
subsystems: [guardrails, platform]
supersedes:
superseded_by:
---

# ADR-0187: An agent's shell cannot reach the service's own port, and can be held to the egress proxy

## Context
A shell with its network on could connect to the control plane, on loopback and on every address of the computer, and could go round the egress proxy. The control plane asks for a sign-in, so only a leaked token made that usable, and tokens do leak: one on a command line can be read (pitfall 97). `fetch_url` and the proxy refused loopback but not the computer's own LAN address. The owner asked on 2026-12-25 for the open items to be built.

## Decision
1. The agent's network tools and the egress proxy refuse the service's own port on the computer's own addresses (`network.OwnPort`). Other ports there stay open, so an agent can still read another service of the owner.
2. Every agent's shell with its network on is refused the service's port, on any computer: Landlock has no rule that refuses, so it allows the other 65,534 ports. No switch.
3. `sandboxing.egress_only`, off by default, lets a shell connect to the egress proxy's port and nowhere else.
4. Both limits come with a socket filter that leaves TCP as the only IP stream, because an MPTCP socket passes Landlock's port rule (measured on kernel 7.0).

The limits apply to spawns marked `AgentShell`, never to guarded programs: the network audit scans that port on purpose.

## Consequences
- About 40 ms once for each shell. An agent cannot reach a service on port 4001 of another computer from a shell either.
- The refused port also carries this service's own `/v1` inference API, so a program an agent runs in its shell cannot call it. There is no switch for this.
- With `egress_only`, `curl`, `git` over https, `npm` and `go` work; git over ssh, programs that ignore `HTTP_PROXY`, name lookups and connecting to a server on localhost do not. Starting one still works.
- On Linux a rule names a port, not an address: with `egress_only` a program can still reach another computer that listens on the proxy's port number. `Effective` says so. On macOS the rule names this computer.
- Not covered: the service's public name through a tunnel, which arrives from outside and meets its own sign-in; and a kernel older than 6.7, which `Effective` reports.

## Alternatives considered
- **`egress_only` on by default**: stops an agent from testing the server it has just started.
- **Refusing every own address**: breaks saved sources that point at another service on this computer.
- **A network namespace**: the unit and AppArmor refuse it (ledger 2026-12-24).
- **seccomp user notification**, so that the service makes the connection: would close the hole above, but needs `seccomp(2)`, which the unit refuses. Open in the plan.

## Links
- SPEC-006 II.7 item 9; `backend/internal/platform/sandbox/ports.go`; `docs/PLANS/cross-cutting/sandbox-lessons-from-srt.md` steps 1 and 2
