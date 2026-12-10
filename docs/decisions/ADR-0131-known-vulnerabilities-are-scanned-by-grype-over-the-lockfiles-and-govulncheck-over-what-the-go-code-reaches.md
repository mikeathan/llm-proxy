---
id: ADR-0131
title: Known vulnerabilities are scanned by grype over the lockfiles and govulncheck over what the Go code reaches
status: accepted
date: 2026-12-10
subsystems: [platform, agent-harness]
supersedes:
superseded_by:
---

# ADR-0131: Known vulnerabilities are scanned by grype over the lockfiles and govulncheck over what the Go code reaches

## Context
CI scanned for secrets (gitleaks) but not for known-vulnerable dependencies. The owner asked on 2026-12-10 for a grype scan in
CI, chosen because it is fast, and for anything that goes well with it. The repo ships Go (the backend and seven stack modules,
each with its own `go.mod`) and one npm lockfile (`frontend/package-lock.json`).

Measured on `main` (e60785a3) on 2026-12-10, from a clean `git archive` export so the scan saw what a checkout sees:

- **grype 0.122.1** (`dir:.`): 35 matches, all with a fix: 8 critical, 15 high, 6 medium, 3 low, 3 unknown. Almost all are
  `golang.org/x/crypto v0.29.0` in `backend/go.mod` (fixed in v0.56.0). The others are `golang.org/x/mod v0.33.0` (backend,
  radio, reminders; fixed in 0.40.0) and `github.com/buger/jsonparser v1.1.1` (backend, agents; fixed in 1.1.2). There were no npm
  findings, and **no Go standard-library findings**: read from a `go.mod`, grype does not report the toolchain (it does for a
  Go *binary*, which is why the workflow keeps its own binary out of the scanned folder).
- **govulncheck v1.10.0**: the backend **reaches** 37 vulnerabilities: 28 in the Go 1.26.2 standard library (all fixed by
  1.26.11; see the correction below), 8 in `x/crypto` (through `routerssh`), and 1 in `mark3labs/mcp-go`. It also lists 22 more that are imported or required
  but not called. Every stack module reaches 8 to 21 standard-library vulnerabilities.

The two tools disagree because they answer different questions: grype asks "is a pinned version known to be vulnerable?", and
govulncheck asks "can this program call the vulnerable function?".

## Decision
We will run both in a separate workflow, `.github/workflows/security.yml`, on every PR, weekly (Monday 05:17 UTC) and on
demand:

- **grype** over the whole repo (`dir:.`, settings in `.grype.yaml`), a pinned release checked against its sha256 like gitleaks,
  installed with its database under `$RUNNER_TEMP` (in the checkout it reported three findings in its own binary).
  It writes a table to the job summary, and a JSON report and a CycloneDX file (dependencies and their findings) as artifacts.
  The database is cached by day.
- **govulncheck** over each Go module on its own (`GOWORK=off`), with the toolchain its `go.mod` names, so the standard library
  that is checked is the one that is built.

Each scan has its own switch. `ENFORCE_GRYPE: "true"` fails the job on a high or critical finding, and
`ENFORCE_GOVULNCHECK: "true"` fails it on any vulnerability the code reaches; "false" only reports. The baseline was red, so both
started as reports. After the owner-approved bumps of 2026-12-10 (below), both enforce. A finding that does not apply is ignored in `.grype.yaml` with its id and a one-line reason, never to hide one
that has a fix.

## Consequences
- A new high or critical advisory in a lockfile, or a new vulnerability the Go code reaches, turns the weekly run red (GitHub's
  failure notice) even when nobody pushes.
- Two jobs to read, but each catches what the other cannot: grype covers npm and unused modules, and govulncheck covers the
  standard library and cuts noise down to reachable code.
- A finding with no fix yet blocks every PR. The way out is a reasoned entry in `.grype.yaml` (grype), or turning one switch off
  with the reason written beside it (govulncheck has no ignore list).
- `ci.yml` keeps its PR-only trigger and its reasoning. The schedule lives only in `security.yml`.

## After the bump (2026-12-10)
The owner approved the bump. All eight modules moved to Go **1.26.12**, not 1.26.9: the first summary picked the "highest fix
version" by sorting strings, so `v1.26.9` ranked above `v1.26.10` and `v1.26.11`, and 1.26.9 still left two reachable standard-library
findings (GO-2026-6809 in `crypto/x509`, fixed in 1.26.10; GO-2026-6859 in `net/http`, fixed in 1.26.11). 1.26.12 is the newest 1.26
patch. `golang.org/x/crypto` moved to v0.56.0, `golang.org/x/mod` to v0.40.0 and `buger/jsonparser` to v1.1.2 (with `x/sync` v0.22.0
and `x/tools` v0.49.0 pulled forward by `go mod tidy`). Afterwards:

- **grype:** 4 matches, none high or critical (`katex` low, `mcp-go` and one `x/crypto` advisory without a severity). It passes with
  `--fail-on high`.
- **govulncheck:** six stack modules are clean. Backend and agents reach one: **GO-2026-6911**, SSRF and credential leak through
  unchecked redirects and the SSE endpoint origin in `mark3labs/mcp-go` v0.43.2 (the MCP client: `transport.NewSSE`,
  `NewStreamableHTTP`). It is fixed only from v1.6.0.

The owner then approved the major upgrade: `mcp-go` v0.43.2 → **v1.8.0** in backend and agents. It brought `google/jsonschema-go`,
`santhosh-tekuri/jsonschema/v6` and `golang.org/x/text`; the agents module was pinned to `x/text` v0.41.0 (the version the backend
already resolved) because v1.8.0 alone selects v0.14.0, which has two high advisories. Production code compiled unchanged. Two
things changed underneath it:

- **Errors are typed.** A 401 is an `AuthorizationRequiredError` ("authorization required") and any other 4xx on initialize is
  `ErrLegacySSEServer`, neither naming the status, so `mcpclient` read both as "can't reach the server" and stopped trying the old
  transport. `statusOf` and `legacyCandidate` (`stacks/agents/mcpclient/conn.go`) now read the types first. A 403 now goes through
  the old-transport attempt, whose "unexpected status code: 403" still classifies as a refused sign-in.
- **The security fix itself:** v1 validates redirects and the SSE endpoint's origin. A server whose SSE `endpoint` event points at
  another origin now fails to connect, as GO-2026-6911 intends.

After it, grype has 2 matches (`katex` low, one `x/crypto` advisory without a severity) and govulncheck finds nothing in any of the
eight modules. Both switches enforce.

Dependabot (`.github/dependabot.yml`) now proposes weekly updates for Go modules, npm and the pinned actions.

## Alternatives considered
- **`anchore/scan-action`**: a marketplace action that downloads grype at an unpinned version. The repo installs scanners as
  pinned, checksum-verified binaries (gitleaks), and the action adds nothing the binary lacks.
- **Trivy**: also scans container images and infrastructure files, which the repo does not ship. For lockfiles alone it adds a
  second tool with the same answer as grype.
- **OSV-Scanner**: overlaps grype for lockfiles and adds a second database to reason about. govulncheck already brings the Go
  advisory database with reachability.
- **SARIF to GitHub code scanning**: needs `security-events: write`. The step summary and artifacts keep the workflow read-only,
  as `ci.yml` is.
- **A separate syft SBOM**: grype's CycloneDX output already lists every dependency it read, without a second binary.
- **`npm audit`**: npm only, and grype already reads the lockfile against GitHub's advisories.

## Links
- Workflow: `.github/workflows/security.yml`; settings: `.grype.yaml`; how to run locally: `CONTRIBUTING.md` → Vulnerability scans.
- The bump and the switch to enforcing: `docs/PLANS/cross-cutting/improvements-2026-12-10.md`.
