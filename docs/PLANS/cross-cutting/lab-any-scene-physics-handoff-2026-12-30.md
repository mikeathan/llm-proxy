---
title: "Handoff: the Lab, physics on any scene"
status: partial
created: 2026-12-30
last_updated: 2026-12-30
specs: [SPEC-003]
subsystems: [admin-ui]
---

# Handoff: the Lab, physics on any scene

**Request:** the owner, 2026-12-30: water vanishes, fire stops, blasts look fake after a second, camera shake is bad, snow and rain do not cover, waves do not
break the lighthouse house; realistic physics in every scene, with user interaction to come later.

**Branch:** `worktree-bridge-cse_01LKRSuQX58rhhUbap6YsQeC`, merged as #581. Two fixes found after the merge (fire running back over blasted ground; blasts not breaking fixed houses of `fx.world`) are in a follow-up pull request from the same branch. **Built:** SPEC-003 2.193, ADR-0213.

**Checks:** build, `npm test`, `go test ./...`, complexity and harness passed for #581; the follow-up changes frontend and docs only. The non-Lab browser specs
were **not** run.

**First step:** `gh pr view` on the branch for its checks.

**Since (2026-12-30, in the follow-up pull request #582):** SPEC-003 2.194, the blast cloud and floating city parts. Reported and not reproduced:
clipping at some angles (ask for a picture; a camera can still enter a building).

**Left**
1. The owner: merge the follow-up, deploy, look on the phone. Speed on a real phone was not measured.
2. Saved scenes with their own logic keep it: the forest scene starts its rain after 36 s or 42 trees (its request asked for it), so a longer fire needs a
   rebuild (ask first; it is a model build).
3. Not tried: Safari, a page a model writes with `land.ignite`, flames on a phone.
4. Looks still weak: flames are small from far off, burnt crowns stay dense, snow has no depth of its own on roofs.
5. The owner's waves were the lighthouse's (break the cottage, also at 6 m) and the blast's (front, gradient, ground redone). Weak still: the meteor's ruin is dim and plain (its view now starts nearer and lower, checked on a desktop-sized page, not a real phone); on a throttled phone-sized page its first 10 s ran at about 31 frames a second with one 129 ms frame. Not tried: a real place (map) struck.
6. Lit windows of a broken house go on glowing in the rubble.
7. Tapping (ADR-0214, SPEC-003 2.195) is in a pull request from `worktree-bridge-cse_01LKRSuR64FTG5W76bB7LFvf`. Left: merge and deploy, the owner's look on a phone; then, if wanted,
   `stage.onPress` so a page decides what a tap means (a public interface and a prompt change, ask first), and grabbing and throwing.
8. The saved river experiment opens looking into a wood, which hides its river: the page's own camera. A rebuild or a change of its code, not the library.

**Trap:** the Lab browser specs reuse whatever serves port 5199; use a copy of `playwright.config.ts` with a port of its own.
