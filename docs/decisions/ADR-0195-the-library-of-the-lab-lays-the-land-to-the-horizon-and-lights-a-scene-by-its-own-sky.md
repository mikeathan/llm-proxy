---
id: ADR-0195
title: The library of the Lab lays the land to the horizon and lights a scene by its own sky
status: accepted
date: 2026-12-26
subsystems: [admin-ui, mcp]
supersedes:
superseded_by:
---

# ADR-0195: The library of the Lab lays the land to the horizon and lights a scene by its own sky

## Context
The owner found the background of every experiment cheap, and cities and places that end too soon (2026-12-26). Five saved scenes showed why: the library had a sky, a sea and a city, but nothing for land. Each page made its own from one coarse sheet, bare hills and a plain of one colour, by a model that cannot see its picture. The builder's rules even said that what is far off needs less.

## Decision
We will lay the land in the library and not in the page: `fx.land` gives any scene in the open its ground, woods, stones, hills and villages to the horizon, by a climate and a setting, and a city stands on the same land. The page writes its subject only.

1. **One sheet, dense in the middle and coarse far off**, with the grain of its soils mixed in the shader by height and slope. Detail is spent by how near a thing is, and less of it on a small screen.
2. **Plants, stones and houses are instanced** and stand in rings: whole near the camera's place, plain further out.
3. **The sky lights the scene.** What the page's own sky looks like is what its surfaces mirror and are lit by, and it follows when the sky changes. A page that has set a background or a light of its own keeps it.
4. **A town thins out** into suburbs, fields and villages with roads between them. They come with a city; on other land only when the page asks for them.
5. **Holes and burns belong to the land** (`crater`, `burn`, `reset`), and the physics, the water and people read its height.
6. **It is a part of its own**, handed only to a page that names a land, a city or living things.

## Consequences
- Saved scenes with a city look different without being built again. Saved scenes with ground of their own keep it until they are built again.
- Beyond the edge of a real map everything is invented: suburbs, fields, hills. The credit of the map covers what is inside.
- A city takes longer to build, about half a second on the owner's computer.
- A page that lays ground of its own on the land flickers. The builder is told so.

## Alternatives considered
- **Only a better rule for the builder**: it would write several hundred more lines for each scene without seeing them.
- **Photographs or ready models**: the frame loads nothing from outside, and they weigh megabytes.
- **A picture painted on a dome**: flat as soon as the camera moves, and wrong in another light.

## Links
- Extends ADR-0188 and ADR-0192. Code: `frontend/src/lab/land/land.ts`, `frontend/src/lab/land/`, `frontend/src/lab/sky/skyLight.ts`.
