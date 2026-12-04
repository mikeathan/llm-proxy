---
id: ADR-0111
title: A source trusts one certificate, pinned by its fingerprint, and offers the one a service presents
status: proposed
date: 2026-12-04
subsystems: [mcp, admin-ui]
supersedes:
superseded_by:
---

# ADR-0111: A source trusts one certificate, pinned by its fingerprint, and offers the one a service presents

## Context
An HTTP source on an https address failed with "the source could not be reached" for Portainer on `https://192.168.50.10:9443`. Portainer
makes its own certificate, and its names are `localhost` and `0.0.0.0`: no authority vouches for it and no name matches the address it is reached
at. The stack's HTTP client trusts only the system's certificate authorities, and every TLS failure was flattened to "could not be reached", so
the owner could not tell what was wrong or fix it. MCP servers already take a certificate-authority *file path* (ADR-0069), which would not help
here: trusting Portainer's certificate as an authority still fails Go's name check.

## Decision
- **Pin, not an authority.** A source has `cert_pem`, the public PEM of the one certificate its service must present. The client (`HTTPOptions.PinSHA256`,
  built by core's `stackport.HTTP`) then accepts a connection whose leaf has that SHA-256 and no other, whatever its names or signer. The chain and
  the name are not checked because the pin replaces them; TLS 1.2 is still the minimum and the dial still goes through the guard. A different
  certificate fails with the same `*tls.CertificateVerificationError` an untrusted chain gives.
- **Offered, never taken.** A read or a search for reads that fails on the certificate returns `untrusted` with the certificate presented (who it names,
  who made it, until when, its fingerprint). The handshake fails before any request, so no sign-in value was sent. The screen shows it and a button, **Trust
  this certificate**, puts it in the form and tries the read again; nothing is saved until Save. This is the autodiscovery. Pasting a PEM is the fallback.
  A certificate that *changed* since it was trusted says so and warns that it can also mean something else answers there.
- **Only a certificate is saved.** `ParseCertificate` refuses any PEM block that is not a CERTIFICATE (a pasted key never reaches settings), bounds the
  size, keeps the first certificate of a chain, and a certificate on a plain http address is refused. The PEM is public, so it is kept in the clear
  beside the address and the ledger (Undo restores it); the sealed key stays sealed.
- **Fixed words.** The failure is `ErrUntrusted` ("the service's certificate is not trusted"), never the transport's text, which names the address.
- The cache key includes the certificate, so a changed pin is never answered from a reading made under the old one.

## Consequences
- Public SDK change: `HTTPOptions.PinSHA256` (a pin is one more way to restrict a client; the option cannot widen trust to anything but a certificate
  the owner looked at). Core's `models.HTTPSourceSetting` mirrors `cert_pem`; the round-trip test guards it.
- MCP servers keep the authority-file path; moving them to a pin is a later, separate choice.
- The source screen's top was quietened in the same change: the internal tool id is gone from the header, the Connection line no longer repeats the
  host, info-level trust notes are one muted line, and the intro line shows only while no source exists.
