---
status: partial
date: 2026-12-04
last_reviewed: 2026-12-04
related_specs: [SPEC-008, SPEC-003]
constitution_references: [I.1, I.2, I.3]
related_plans: [sources-and-panels.md]
evidence: Owner, 2026-12-04: a Portainer source on https://192.168.50.10:9443 said "the source could not be reached"; asked for a Trusted certificate (paste or fetch, autodiscovered if possible) and a quieter top of the source screen.
---

# Source trusted certificate: handoff (v0.169.0)

**Branch:** `sources-trusted-certificate`, from main at v0.168.0 (#371). Not committed or pushed (the branch still tracks `origin/main`; push with
`git push -u origin sources-trusted-certificate`). Merge order: none. ADR-0111 is `proposed`.

## Built
- Pin by SHA-256, not an authority: Portainer's certificate names only `localhost` and `0.0.0.0`, so trusting it as a root would still fail the name check.
  `stacksdk.HTTPOptions.PinSHA256` (core's `stackport/http.go`), `Source.CertPEM` (`sources/cert.go`), core's `HTTPSourceSetting.CertPEM` mirror.
- Test and Find reads answer `untrusted` with the certificate presented (LAN hosts only); the screen's **Trust this certificate** fills the form and tries again.
  A pasted PEM is the fallback; a key in it is refused. A model's draft never carries a certificate.
- Screen: header no longer shows the tool id, the Connection line no longer repeats the host, notes are one muted line, the intro line shows only with no source.
- Checked: stackport, sources, stacks/agents and sdk tests, core round trip, complexity, harness, frontend tests and build, visual (same 21 failures as pristine main:
  design x16, models x4, newsroom-briefs x1). A throwaway test against the real Portainer: unpinned offered the certificate (fingerprint 4D:E2:11:FD…52:95:28); pinned
  passed the handshake and got a 401 (no key sent). That test is deleted.

## Left (the owner, after deploy on vertex)
1. Test `stacks` on the Portainer source: the card offers the certificate; Trust it; the read then answers; Save; a panel or the assistant reads it.
2. Confirm the first screen after Save shows the certificate (Connection, Certificate) and "Stop trusting it" removes it.
3. Decide: move MCP servers from a certificate-authority file path to the same pin (not done; ADR-0111 Consequences).

## Traps
- Core's `models.HTTPSourceSetting` copies the stack's source: a new field must be added there and to `agents_settings_roundtrip_test.go`.
- `httptest.NewTLSServer` shares one certificate across servers.
