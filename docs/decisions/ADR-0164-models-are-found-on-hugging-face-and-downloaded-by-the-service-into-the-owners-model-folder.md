---
id: ADR-0164
title: Models are found on Hugging Face and downloaded by the service into the owner's model folder
status: accepted
date: 2026-12-22
subsystems: [orchestrator, admin-ui]
supersedes:
superseded_by:
---

# ADR-0164: Models are found on Hugging Face and downloaded by the service into the owner's model folder

## Context
A local model had to be found, chosen and downloaded by hand, then added on the Models page. The owner asked for a search of Hugging Face with downloads into the defined model folder, with pause,
resume, clearing and an account for models that have terms. The service runs under a systemd unit that may write only its data root.

## Decision
1. **The service downloads, not the browser.** One download at a time, at most 50 in the list. Requests use the guarded client (Constitution I.2), not the provider carve-out: this is not inference traffic.
2. **The caller names a repository and a file, nothing else.** Size, SHA-256 and address come from the hub, for one commit. A file without a SHA-256 is not offered. Bytes are taken only from
   `huggingface.co` and `*.hf.co`, kept as `.part`, and get their real name only when the checksum is right. No file is ever replaced.
3. **A download the owner started goes on after a restart; one they paused does not.** What has arrived is read back and checked before it is continued.
4. **The publisher's label (Q4_K_M) is shown, never stored as metadata** (Constitution III.1). Quality is judged by bits per parameter, and the fit by this computer's memory.
5. **No account is needed for a model without terms**, and a token that no longer works does not stop such a download either (checked on the real site, 2026-12-22). A model with
   terms answers nobody without an account, so its page offers a search for other publishers' copies that have none. **An account is one "Read" token**, tried first, kept in the encrypted secrets store, never answered back. Saving and removing it needs the passphrase, as every stored secret does. It is sent to
   `huggingface.co` only: a redirect to any other host, a subdomain included, does not carry it. The hub's own `auth-check` says whether a model with terms is open to the account.
6. **Only a file this list brought can be deleted here**, at the size it came, and not while a model uses it.
7. **Writing to the model folder is a choice in `setup.sh`** (`access`), off by default: an ACL on the folder's directories and a systemd drop-in with one `ReadWritePaths`. The service
   cannot change the model files already there, but write access to a folder also allows deleting or renaming what is in it.

## Consequences
- What is searched for is told to Hugging Face; the page says so. Nothing is asked before the page is opened.
- A process that takes over the service could write into the model folder, and delete or rename the models in it, once the owner allows it.
- `model-downloads.json` is one more file in the data root.

## Alternatives considered
- **`huggingface-cli` or llama-server's own `-hf`** — a second cache outside the model folder, no guardrails, no progress to show.
- **Download into the data root** — needs no grant, but the models would not be where the owner keeps them, on a disk that may be too small.
- **OAuth sign-in** — needs a registered application and a public callback address; a token works on a computer that is only reachable at home.
- **Parallel downloads** — share one connection and make the disk check guesswork.

## Links
- SPEC-003 2.147 · SPEC-005 1.14 · [learnings](../learnings/orchestrator.md) · [install guide](../service_setup.md)
