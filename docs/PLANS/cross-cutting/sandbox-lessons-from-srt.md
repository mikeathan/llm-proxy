---
status: partial
date: 2026-12-23
last_reviewed: 2026-12-24
related_specs: [SPEC-006, SPEC-015]
constitution_references: [I.1, I.5, II.3]
related_plans: [sandbox-and-egress-residuals, opensandbox-evaluation]
evidence: Owner, 2026-12-23 - "include a plan for future work to improve our sandboxing following the work done here github.com/anthropics/sandbox-runtime just include as plan only". Read at commit 47408b19 - README (network, filesystem, seccomp, violations, limitations), src/sandbox/linux-violation-monitor.ts, src/sandbox/resolved-address-guard.ts (their opening parts). Ours - platform/sandbox, core/egress, platform/network/ip.go, docs/services/llm-proxy.service. Nothing installed or run.
---

# Sandbox: what to take from sandbox-runtime

**Status:** partial. Step 4's signal part is built (2026-12-24); the rest is a plan. Each step needs the owner's yes, and the marked ones a SPEC amendment first.
srt was run on 2026-12-24 (`docs/learnings/guardrails.md`): the verdict below stands for Linux.

[sandbox-runtime](https://github.com/anthropics/sandbox-runtime) (srt; Apache-2.0, "beta research preview") confines one command and what it starts, as our jail does. [OpenSandbox](opensandbox-evaluation.md) runs a separate environment
instead. So srt's ideas fit ours closely, although its program does not.

## Do not adopt the program
- **It cannot run under our unit.** Five settings in `docs/services/llm-proxy.service` each stop it alone (run 2026-12-24): `RestrictNamespaces`, `MemoryDenyWriteExecute`, `RestrictAddressFamilies`, `SystemCallFilter` and the `ProtectKernel*`/`ProtectControlGroups` group. Loosening the unit to gain a jail would weaken the service itself. Vertex's AppArmor setting stops it outside the unit too.
- It is a Node package with `bubblewrap`, `socat` and `ripgrep` beside it. Ours is one Go binary that confines its own child.
- ADR-0033: the sandbox is core and is not swapped. Take ideas, write them in Go. Copying code or its filter would need the licence notice.

## Side by side
| Subject | srt | Ours | Better |
|---|---|---|---|
| Reading files | everything, minus a deny list | nothing, plus a list (Landlock) | **ours** |
| Writing files | an allow list, minus protected paths inside it | an allow list; no exceptions inside it | srt |
| Network off | no network namespace | every IP socket refused (seccomp), TCP too (Landlock) | equal |
| Network on | only through its proxies, enforced by the system | the proxy is a request (`HTTP_PROXY`); a shell can go round it | **srt** |
| Which hosts | default deny, per command, asks when undecided | one list for the whole process, default allow | **srt** |
| Address behind a name | loopback, link-local, multicast, **this machine's own addresses**, broadcast, cloud metadata | loopback, link-local, multicast, `0.0.0.0` | srt |
| Unix sockets, `io_uring` | refused (seccomp) | refused (seccomp) | equal |
| Other processes | not visible (process namespace) | visible; not signallable since step 4 | srt |
| A refusal | reported with a reason the model can read | the program's own "permission denied" | srt |
| macOS | Seatbelt | Seatbelt, built 2026-12-24 (ADR-0186), checked on macOS 15.8 and 26.7 | even |
| What is really enforced | an error when it cannot be set up | `Effective` reports it, per surface | ours, for a host without the mechanism |

## Steps, in order of value for the work
Every step starts with a probe in `platform/isolation/isolationtest` that fails on today's code. A gap below marked *read* was found by reading, not by running it: if its probe passes, drop the step and write that down.

### 1. This machine's own addresses are always blocked (small)
- **Built 2026-12-25 (ADR-0187), the second option:** the service's own port is refused on own addresses, in the tools and the proxy, and to shells on any address. **Left:** the rest of `0.0.0.0/8`, broadcast, metadata addresses outside link-local, IPv4 inside IPv6 beyond the mapped form.
- **Gap (read):** `network.CheckAlwaysBlocked` (`backend/internal/platform/network/ip.go`) refuses loopback but not the machine's LAN or tailnet address. A service listening on all interfaces answers there too, so with LAN access on, `fetch_url` or the
  proxy can reach the control plane by that address. Also not refused: the rest of `0.0.0.0/8`, broadcast, the metadata addresses outside link-local, and IPv4 inside IPv6 beyond the mapped form.
- **Do:** add them to the one classifier. Read the interfaces with a short cache, since addresses change. Keep the error's class and never name the address to the caller.
- **Decide first:** the owner may have the agent read a service of their own on this machine by its LAN address (a saved source, a Home Assistant). `scanscope` and `stackport` use the same classifier. Either saved sources and declared scan scopes stay
  allowed by name, or only the service's own ports are refused on own addresses. **Recommended: the second,** since the control plane is what matters and nothing the owner uses breaks.
- **Accept:** the admin port is refused by every address of the machine, in `fetch_url`, through the proxy and after a redirect; a LAN scan and the saved sources work as before.

### 2. A shell with network goes through the proxy, enforced (large, SPEC-006 II.7 item 5)
- **Built 2026-12-25 (ADR-0187) with the port rule and the socket filter:** `sandboxing.egress_only`, off by default; the hole below is stated in `Effective`. `curl`, `git` over https, `npm` and `go` were run through it. **Left:** closing the hole (user notification needs a unit change), a SOCKS5 proxy, and git over ssh.
This is option (b) with (c) of [`sandbox-and-egress-residuals.md`](sandbox-and-egress-residuals.md) Phase 2, which stays the home of that decision. srt shows that it works in daily use, and what it costs.
- **Do, without namespaces:** a third network state, `proxy only`, beside off and on. Landlock ABI 4 allows TCP connect to the proxy's port alone; the seccomp filter refuses every IP socket that is not a stream, so no UDP and no DNS of its own (names are
  resolved in the proxy).
- **Known hole, to state in `Effective`:** a Landlock network rule names a port, not an address, so a child can reach any host that listens on that same port number. It knows the
  number from its own environment, and an attacker's server can listen on every port. So this alone stops programs that go round the proxy without meaning to, the admin port and most of the LAN, but not code written to get out.
- **To close the hole, measure this first:** seccomp user notification, where the service itself makes the child's connection and hands it over, so the address is ours to check and no namespace is needed. If it holds, it replaces the Landlock rule. If it
  does not, ship the smaller promise in plain words or not at all; never report it as enforced.
- **What breaks:** programs that ignore `HTTP_PROXY`. srt's answers: a SOCKS5 proxy beside the HTTP one for other TCP, and `GIT_SSH_COMMAND` with a proxy command for git over ssh. Measure first which programs the agents really use.
- **Local servers:** a dev server the agent starts and calls on `localhost` stops working, as Landlock refuses the bind and the connect. Decide between a small allowed port range and leaving such work in the `on` state.
- **Found 2026-12-24:** seccomp user notification needs `seccomp(2)`, which the unit refuses, so that way needs a unit change; Node crashes under `MemoryDenyWriteExecute`, so `npm install` below is likely to fail there whatever the proxy does. The port rule alone worked in a prototype.
- **Accept:** `curl --noproxy '*'`, a raw socket from Python, a UDP datagram and a DNS query all fail, also to a host listening on the proxy's own port number; `git clone` over https, `npm install` and `go get` work.

### 3. Hosts for each run, and a question for an undecided one (medium, needs 2)
- **Gap:** one token and one host list for the whole process (`startEgressProxy`), and LAN or internet cannot be told apart for a shell.
- **Do:** a random token per run (128 bits or more, never derived from the run) as the proxy's user; the proxy looks up that run's scope. Order as in srt: denied list, allowed list, the run's own list, then ask, else refuse. The question is the existing
  approval flow, not a new one. The run's token ends with the run.
- **Never:** a run's list widening the host's ceiling (SPEC-006 II.7 item 2).
- **Accept:** two runs at once with different scopes each get their own; an ended run's token is refused; no answer within the limit means no.

### 4. The jail and other processes (small)
- **Built 2026-12-24 (signals):** SPEC-006 1.16, `signal denial` in the conformance suite. Vertex runs kernel 7.0 (ABI 8), so it is enforced there. **Left:** the abstract Unix socket scope, which matters only for a child that is allowed Unix sockets.
- **Gap (was read, confirmed by running):** a jailed child runs as the service's user, and Landlock's signal and abstract-socket scopes are not asked for (`createRuleset` leaves that field zero). So a child may be able to stop the service or a model server with a signal.
  Reading or tracing them should already be refused by Landlock; prove it.
- **Do:** ask for both scopes where the kernel has them (ABI 6, kernel 6.12 or later). No namespace for this.
- **Accept:** the probe sends signal 0 to its parent's parent and is refused on a new kernel; `Effective` says which it is.

### 5. Files that run later, outside the jail (medium)
- **Gap (read):** a granted folder is writable whole (`DefaultProfile`, ADR-0094). An agent can write `.git/hooks/pre-commit` or `core.hooksPath` in `.git/config` of the owner's own repository, and the owner's next `git commit` runs it as the owner. srt
  always refuses those, with shell start-up files, editor folders and agent settings.
- **Limit:** Landlock only adds rights, so it cannot take a file out of a folder it has granted. srt does that with mounts, which we cannot make.
- **Do:** (a) the file tools refuse writes to a fixed list; (b) for a shell, compare those paths in each granted folder before and after a command, and tell the owner in plain words what changed, with one press to put it back. (b) detects, it does not prevent:
  the text must say so.
- **Accept:** a changed hook is reported before the run ends; a normal `git commit` by the agent reports nothing.

### 6. A refusal says why (small to medium)
- **Do first:** the proxy's 403 carries a fixed sentence for the model: which class of rule refused, and what to do instead. No text from the site or the request goes in it.
- **Then, for files:** when a command fails with "permission denied" on a path outside the grants, add one line naming the workspace and the granted folders. This is a hint from our own profile, and it needs no tracing.
- **Not:** srt's Linux monitor (a seccomp observer reading the child's memory). Its own source says that those paths are attacker-controlled and must never decide anything. Much machinery for a hint.
- **Accept:** a small model that hits a refusal asks for access or stops, instead of trying other commands. Count the calls before and after.

### 7. Later, only if asked for
- **Credentials the agent never sees:** srt puts a stand-in value in the environment and the proxy swaps the real one in for named hosts. It needs the proxy to open TLS with a certificate of its own. Useful for `git push` or `gh`, but a new secret path
  through the proxy: an ADR first (Constitution I.5), and the owner's own wish for it.
- **macOS:** built 2026-12-24 (ADR-0186), checked on macOS 15.8 and 26.7: Seatbelt through `sandbox-exec`, as srt does.
- **MCP servers in the jail:** srt's main example. We speak only HTTP to MCP servers (SPEC-008 II.1), so there is no process to confine. If stdio is ever added, the jail is a condition of it, not a later step.

## To check before step 1
- What the service does with a `sandboxing` block it cannot read. srt stops, because a default is a different config and not a weaker one. Ours must not start with a jail the owner did not choose.
- The kernel on vertex: 7.0, Landlock ABI 8 (checked 2026-12-24).

## Rejected
- Reads allowed by default, as srt does: our deny by default is stronger.
- A setting like srt's weaker nested mode: a switch that quietly weakens the jail is what ADR-0033 forbids.

## Remaining Work
What is marked left under steps 1, 2 and 4, and steps 3, 5, 6 and 7. The owner picks. 5 matters most if folders are granted for writing.
