---
name: llamacpp-setup
description: "Local llama.cpp server setup: arguments, GPU tuning, systemd, and performance data. Use when configuring or tuning a local model server."
metadata:
  last_reviewed: "2026-12-22"
---

# llama.cpp Server — Setup, Args & Tuning

**Skip:** cloud providers (`provider-integration`); proxy code changes.

**Source docs:** `docs/services/llm-proxy.service`. For GPU cost of the metrics and UI (not model tuning): `docs/audits/gpu-performance-audit.md`

---

## Build

```bash
git clone https://github.com/ggml-org/llama.cpp
cd llama.cpp
cmake -B build -DGGML_VULKAN=ON
cmake --build build --config Release -j
```

For AMD Radeon 780M (integrated GPU), use Vulkan backend. Check available GPUs:
```bash
vulkaninfo --summary
```

## Recommended Server Args

```bash
--ctx-size 8192
--parallel 1
--n-gpu-layers 999
--flash-attn on
--threads 8
--batch-size 2048
--ubatch-size 512
--temp 1.0
--top-p 0.95
--top-k 64
--repeat-penalty 1.12
--repeat-last-n 256
--frequency-penalty 0.5
--presence-penalty 0.5
```

**Key points:**
- `--repeat-penalty 1.0` (default) disables repetition prevention — must set to 1.12+
- `--frequency-penalty` and `--presence-penalty` add extra guardrails against loops
- `--temp` applies unless the model config sets a temperature above 0, which the API call then sends
- `--ctx-size 8192` is small for Gemma 4 (native is 131072) — increase if you have the VRAM
- `--flash-attn on` enables flash attention for memory efficiency

## Performance on AMD Radeon 780M (Gemma 4 4B)

Recorded figures for one host; measure on yours before relying on them.

| Metric | Value |
|--------|-------|
| Prompt processing (cold) | ~500-650 tokens/s |
| Prompt processing (warm) | ~200-350 tokens/s |
| Generation | ~20-22 tokens/s |
| Reasoning budget per turn | 910 tokens (max_tokens / 3) |
| First-prompt eval | 6-7s (cold) → 0.3-0.6s (warm) |

## Provider vs Model Args

- **Model launch args** (the model's editor, *llama-server arguments*, with the engine's default ones switched off) — passed to the llama.cpp CLI. A model with its own args uses them *instead of* the provider's default args, so include everything it needs. Only applies to locally launched models.
- **Provider params** (temperature, max_tokens, and the reasoning budget, sent to local servers as `thinking_budget_tokens`) — sent in the API request body to the LLM server. These override the server's defaults.
- When connecting to a remote llama.cpp server via OpenAI-compatible API, only the API request params reach the server. The launch arguments are meaningless for remote models.
- **Flags change between llama-server versions, and an unknown one stops it at start.** `GET /admin/api/engine` lists what the installed one takes; the editor names what it refuses. Dropped so far: `--mlock` (now `--load-mode mmap+mlock`), `--no-mmap` (now `--load-mode none`), `--n-batch`, and every `--flag=value` form.
- `--host`, `--port` and the model's file are set by the app and refused among the arguments.

## systemd Service

```ini
# Minimal dev unit. The canonical hardened deployment unit is
# docs/services/llm-proxy.service (dedicated user, strict lockdown), rendered
# by setup.sh.
[Unit]
Description=LLM Proxy
After=network.target

[Service]
Type=simple
User=llm-proxy
WorkingDirectory=/var/lib/llm-proxy
# Single-root layout: LLM_PROXY_HOME=<dir> holds settings, DB, logs, workspaces.
Environment=LLM_PROXY_HOME=/var/lib/llm-proxy
ExecStart=/usr/local/bin/llm-proxy
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=full
```

**Dedicated service user + local GPU model (critical):** the unit in
`docs/services/llm-proxy.service` runs the service under a dedicated
unprivileged user and the proxy launches `llama-server` as a child, so that user
must be in the GPU device groups or llama.cpp reports
`warning: no usable GPU found, --gpu-layers option will be ignored` and silently
falls back to CPU:

```bash
sudo usermod -aG render,video llm-proxy   # groups exist on Ubuntu/Arch/Fedora
sudo systemctl restart llm-proxy
sudo -u llm-proxy rocm-smi                # must list the GPU (AMD)
```

`setup.sh` now does this automatically for new and existing service users. Also
note the unit's memory/`mlock` settings: `MemoryMax`/`MemoryHigh` are
host-relative (a fixed 8G cannot hold a 35B Q4 model, especially on a
shared-memory iGPU), and `LimitMEMLOCK=infinity` is required for `--load-mode
mlock` since `CapabilityBoundingSet=` leaves no `CAP_IPC_LOCK`.

**Diagnosing a dead model:** the proxy buffers llama-server stdout/stderr and
retains it after the model exits, so `GET /admin/api/logs` returns the crash
output (`logs`) plus the recorded exit error (`error`) even when `running:false`.
The same output also reaches the journal (`journalctl -u llm-proxy`). Kernel OOM
kills show up separately: `journalctl -k | grep -iE "oom|killed process"`.

## Important Gotchas

- The server's `--temp` is ignored when our code sends `temperature` in the API request. Server-level penalty flags (`--repeat-penalty`, etc.) still apply because our `ChatRequest` has no fields for them.
- `--ctx-size 8192` → `context_budget` ≈ **21848 chars**: `(ctx − max_tokens) × 4`. The output reserve is `ctx/3`, capped at 4096 for windows of 16384 or less. The 4 chars/token is nominal and overstates dense tool output; the assistant corrects it from the server's own token counts. A larger ctx-size raises the budget with no manual change.
- The GGUF file's built-in chat template is used. If it's outdated, llama.cpp warns `detected an outdated gemma4 chat template, applying compatibility workarounds`. Update the GGUF if possible.
