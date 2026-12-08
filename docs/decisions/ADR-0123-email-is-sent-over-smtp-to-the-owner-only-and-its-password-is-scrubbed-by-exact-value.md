---
id: ADR-0123
title: Email is sent over SMTP to the owner only, and its password is scrubbed by exact value
status: accepted
date: 2026-12-08
subsystems: [communication, platform]
supersedes:
superseded_by:
---

# ADR-0123: Email is sent over SMTP to the owner only, and its password is scrubbed by exact value

## Context

The owner asked for an email connector whose account cannot be compromised through the assistant ([plan](../PLANS/ARCHIVE/cross-cutting/email-connector.md)). Four questions had real alternatives: the transport, how the egress allow-list applies, what the jail changes, and how a password with no recognisable shape is kept out of logs and recordings. Evidence: the Hermes agent's email adapter and redaction modules (read from its public repository, nothing run); `core/tools/redact.go` (patterns only); `platform/storage/masking.go` (a mask showed the first and last four characters of any secret longer than eight); `core/egress/egress.go` and `bootstrap.go` (the allow-list is the egress proxy's policy and only runs when `sandboxing.egress_proxy` is set).

## Decision

1. **SMTP, over a connection that is always encrypted** (implicit TLS or STARTTLS the server must offer, TLS 1.2 or newer, certificate verified against the host name; no plain mode, no skip-verify). Not a relay's HTTPS API: that serves one vendor, and the one checked (Resend) needs a domain the owner controls before it sends to anyone but the account's own address. SMTP reaches every provider, with or without a domain, and the guarded dial applies.
2. **The egress allow-list applies to email under the same condition as to Telegram**: when the egress proxy runs, the notifier asks the proxy's own policy (`egress.HostListPolicy`, built once in `bootstrap.go`) before it dials. With the proxy off, no allow-list is enforced for any connector. Constitution I.1 and I.2 require only the guarded dial, which email uses.
3. **A missing jail warns and does not refuse.** The Telegram bot token sits in the same secrets file with the same exposure, so refusing for email alone would be inconsistent. Settings shows a notice, from the same sandbox state the Exposure card reads, when file confinement is off.
4. **Exact-value redaction.** A connector registers the password it holds (`tools.RegisterExactSecret`, one value per owner, at least eight characters, longest first, pruned on every rebuild), and `RedactForRecording` and every email error path scrub it by exact match. Patterns cannot find a password the owner chose. Errors from the notifier are fixed sentences; a server's reply, which can quote the password, is never passed on.
5. **A short secret shows nothing in a mask**: `MaskKey` reveals the first and last four characters only for a secret of 32 or more characters. `ResolveMaskedKey` refuses a mask that fits more than one key.
6. **Where mail goes needs the passphrase.** Adding an email connector, or changing where one sends, is a step-up write. The notify port still names a channel type, never an address (ADR-0068).

## Consequences

- Email needs no new dependency (`net/smtp` over a `*tls.Conn`). `net/smtp` is frozen and takes no context, so the notifier sets a deadline and closes the connection when the context ends.
- With the proxy off, email and Telegram both reach any host the guardrails allow. An operator who relies on the allow-list must run the proxy.
- OAuth sign-in is not built. A provider that stops accepting app passwords cannot be used until it is.
- Keys under 32 characters now show `***` in the admin API.
- The rate limit is package-level, because connectors are rebuilt on every settings change.

## Alternatives considered

- **Relay HTTPS API first** — one vendor; needs a verified domain in the case checked.
- **Refuse to enable email without a jail** — inconsistent with Telegram, and unusable on a machine where the jail is unavailable.
- **Apply the allow-list whenever one is configured, even with the proxy off** — email would fail where Telegram works under the same settings.
- **A plain or skip-verify option for old servers** — Hermes offers one; here a downgrade would put the password on the wire.

## Links

- SPEC-009 §7; [plan](../PLANS/ARCHIVE/cross-cutting/email-connector.md); ADR-0068.
