---
description: Staff-level Go backend and agentic workflow engineering guide optimized for AI coding assistants.
---

# Staff Go Backend & Agentic Engineering Constitution

> Language-agnostic clean-code principles (naming, functions, comments, smells,
> SOLID, emergent design) live in [`.agents/skills/clean-code/SKILL.md`](../skills/clean-code/SKILL.md);
> this file is the mandatory Go-specific layer on top.

## Core Principles

-   Correctness before cleverness.
-   Keep business rules in the domain, infrastructure at the edges.
-   Prefer composition over inheritance.
-   Small interfaces; concrete constructors.
-   Fail fast on invalid configuration.
-   Measure before optimizing.

## Architecture

-   Use Clean Architecture with explicit boundaries.
-   Separate Domain, Application, Infrastructure and Transport.
-   Dependencies point inward.
-   Domain contains no framework, HTTP, SQL or LLM code.
-   Prefer events over tight orchestration.

## Domain-Driven Design (mandatory for new features and new packages)

-   Model each new feature as a bounded context: one package under `internal/core/<context>/` that owns its own
    vocabulary (the ubiquitous language: name types, methods and errors in the terms the SPEC uses).
-   Aggregate roots enforce invariants: state changes only through the root's methods, never by writing fields from
    outside; a method either leaves the aggregate valid or returns a typed error.
-   Value objects are immutable and compared by value; validate in the constructor so an invalid one cannot exist.
-   Repositories persist whole aggregates behind an interface the domain package defines; the SQL, file or HTTP
    implementation lives at the edge (`platform/` or the transport layer), never in the domain.
-   Domain events record completed business actions in the past tense; publish them through the event bus, and keep
    other contexts reacting to events or calling a small interface, never importing each other's internals.
-   Application services orchestrate (load, call the aggregate, save, publish); they hold no business rules.
-   DTOs and wire types stay in transport; map to domain types at the boundary.
-   Existing packages that are not DDD-shaped are not rewritten as a side effect of a task; move them toward this shape
    only when a plan says so, and never make a new feature depend on their internals.

## Context

-   `context.Context` is the first parameter.
-   Never store or pass to a constructor a request-scoped context (one that ends with a request or a call); give it to
    the method that does the work.
-   An object that owns background work may take the application's lifecycle context (the root context, or one derived
    from it) in its constructor or in a method such as `Start`, and keep it to derive the contexts of that work. The work
    ends when that context ends, and `context.Background()` is not a substitute for it (Constitution II.2, II.14).
-   Every blocking operation must observe `ctx.Done()`.

## Concurrency

-   Channels for ownership transfer.
-   Mutexes for shared mutable state.
-   Check channel closure (`v, ok := <-ch`).
-   Every goroutine has a termination path.
-   Bound concurrency with worker pools.

## Lifecycle

-   Constructors allocate only.
-   `Start()` performs I/O.
-   `Stop()` drains work with timeout.
-   Components expose Start, Stop, Health and Ready where appropriate.

## Agent Architecture

-   LLM plans; tools execute.
-   Business rules never live in prompts.
-   Keep planner, memory, tools and executor separate.
-   Bound every agent loop by time, iterations and token budget.

## Tool Design

-   Stateless where possible.
-   Idempotent.
-   Deterministic.
-   JSON schema versioned.
-   Validate all inputs and outputs.

## State Machines

-   Explicit states and transitions.
-   No boolean state flags.
-   Invalid transitions return typed errors.
-   Emit domain events on transitions.

## Errors & Resilience

-   Use typed errors.
-   Retry only transient failures.
-   Exponential backoff with jitter.
-   Never parse error strings when structured data exists.
-   Respect context cancellation.

## Observability

-   Structured logs.
-   Correlation, request and trace IDs.
-   Metrics for latency, failures, retries, queue depth and inflight
    work.
-   Never log secrets or prompts by default.

## Performance

-   Benchmark before optimization; benchmark hot paths.
-   Avoid unnecessary allocations.
-   Keep queues bounded.

## APIs

-   Version breaking contracts.
-   Validate requests.
-   Prefer idempotent commands.
-   Keep DTOs separate from domain models.

## Testing

-   Table-driven tests.
-   Race detector (`-race`) when concurrency or lifecycle code changed (matches `AGENTS.md`).
-   Contract tests.
-   **Test files mirror the source file they test.** `foo.go` → `foo_test.go`; a
    platform-specific source keeps its suffix (`foo_linux.go` → `foo_linux_test.go`,
    `foo_other.go` → `foo_other_test.go`; a cross-platform test for a
    `darwin || linux` source mirrors the source name and repeats its build tag). Do
    NOT create `<feature>_test.go` files with no matching source file — merge the
    tests into the file that mirrors the source. Test-only seams belong in the
    `_test.go` that mirrors the source they support, never in production files.

## Security

-   Least privilege.
-   Validate all external input.
-   Escape output.
-   Rotate secrets.
-   Never trust LLM output.

## Go Idioms

-   Return concrete types from constructors.
-   Consumers depend on interfaces.
-   Wrap errors with `%w`.
-   Use `errors.Is` and `errors.As`.
-   No hardcoded values: strings, ints, floats in logic → named `const` at file top. Errors included.
-   Prefer standard library first.
-   **Write modern Go for the go.mod toolchain (not version-pinned advice):** target the Go
    version declared in `backend/go.mod` and use the newest stdlib idioms that version
    supports — `any` over `interface{}`, `slices`/`maps` stdlib packages, builtin `min`/`max`,
    `clear`, `errors.Join`, per-iteration loop variables (Go ≥1.22) — instead of hand-rolled
    helpers. When unsure what the installed toolchain offers, check it directly (`go doc
    builtin`, `go doc slices`, `go doc maps`) rather than trusting remembered release notes;
    never hard-pin a rule to one minor Go release.
-   **Pointer to a value:** use the builtin `new` — `new(T)` for a zero value, `new(expr)`
    (Go 1.26+) for a non-zero literal. Do not add `ptr(x)`-style wrapper helpers: the
    `newexpr` analyzer (`go tool fix -newexpr`, gopls modernize) flags any
    `func f(x T) *T { return &x }` and rewrites its call sites to `new(x)`.
-   **Domain vocabulary with a fixed value set → typed string enum, never a bare `string`:**
    `type X string` + named constants + a `Valid()` method. Persisted enums live in the
    leaf `models` package (precedent: `WorkloadClass`, `LoopStrategy`); consumer packages
    alias (`type Name = models.X`) rather than duplicating the enum or inverting the leaf
    dependency. Wire structs that cannot reference the enum (import cycle) keep `string`
    and convert at the boundary — the domain/config layer never holds a raw string where a
    typed enum is possible.
-   **Keep function signatures small — 0–3 parameters is the ideal, 4 is the review ceiling,
    and anything past 4 must take a parameter/options struct.** Long positional lists are
    order-sensitive, unreadable at call sites, and a signal that the inputs are one cohesive
    unit (Clean Code: prefer niladic, then monadic, then dyadic; triadic where unavoidable;
    polyadic needs justification). When a call needs four or more values that travel
    together, group them into a named struct (`Options`, `Config`, `Deps`, `WorkspaceView`,
    `Policy`) and pass the struct — never grow a signature one argument at a time. The rule
    counts boolean/mode flags and `nil`-able sentinels too; those are the first candidates
    for an options struct. Precedents in this repo: `shell.WorkspacePolicy`,
    `assistant.AgentOptions`, `sandbox.WorkspaceView`, `egress.HostListPolicy`,
    `toolregistry.AgentStackDeps`. Enforced in code review; prefer the struct up front because
    no linter reliably catches signature bloat.
-   **One home for shared utilities — never re-derive the same conversion or
    constant in two packages.** If two call sites need the same arithmetic, name it
    once in the package that owns the concept and import it (precedent:
    `platform/units` for KiB/MiB/GiB → bytes, used by storage accounting, sandbox
    rlimits and fetch limits). Inline `1024`/`<<20`/`<<30` arithmetic at call sites
    is a bug farm; the same goes for duplicated small helpers that already exist in
    a shared package.
