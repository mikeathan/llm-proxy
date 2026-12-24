---
status: partial
date: 2026-12-24
last_reviewed: 2026-12-24
related_specs: [SPEC-003, SPEC-013, SPEC-017]
constitution_references: [IV.6]
evidence: Owner, 2026-12-24 - "I want more map on mobile", the brief's weather colours "don't match with the overall theme", and the Appearance page "look terrible ... revisit completely".
---

# More map on a phone, the weather's colours, and a new Appearance page (handoff)

**Status:** partial. All of it is built and checked, and is on the branch `phone-map-and-themes`. Left: merge, deploy and a try on a real phone.

## State
On the branch `phone-map-and-themes` (from `69fb0ff0`), pushed for review, not merged, not deployed.
- **Around me on a phone** (SPEC-017 1.7, SPEC-003 2.156): `App.vue`, `components/layout/` (`BottomTabs.vue`, `AdminHeader.vue`), `composables/ui/usePhoneFill.ts`, `views/DashboardView.vue`, `components/dashboard/boardViews.ts`, `components/places/`, `composables/places/usePlacesMap.ts`.
- **Weather drawing** (SPEC-013 1.48): `components/weather/WeatherSky.vue`, pitfall 102.
- **Appearance** (SPEC-003 2.157, ADR-0185; the owner chose A, Studio): `components/settings/` (`AppearanceSettings.vue`, `ThemeEditor.vue`, `ThemeSample.vue`), `constants/appearance.ts`.
- **Themes** (ADR-0185): `styles/tokens.css`, `types/theme.ts`, `theme/presets.ts`, `public/theme-boot.js`.
- `frontend_dist/index.html` is rebuilt. The branch `sandbox-signal-scope` rebuilds it too: whichever merges second builds it again.

## Left
1. Owner: merge and deploy.
2. A try on a real phone: only a browser at phone sizes was used.

## Traps
- `playwright.config.ts` uses a server that is already on port 5199, whoever started it. With another worktree at work, check whose it is, or the run tests that one's code.

## First file
`git status`, then ADR-0185.
