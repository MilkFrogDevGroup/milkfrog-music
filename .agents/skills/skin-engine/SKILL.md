---
name: skin-engine
description: "Use milkfrog-music's skin engine correctly: render scene-backed pages, add Style or Pages parts, change tokens, capabilities or layout, register a skin, and verify it. Load before changing internal/skin, internal/scene, skin-related app views, theme switching, or skin tests."
---

# Skin engine

The app separates **what a page shows** from **how a skin draws it**. `internal/app` owns state, network and behavior; it describes a page as `scene` data. A skin draws that data through `Style` parts and `Pages` frames. `classic` is the default drawing for everything; `milk` is the reference skin that overrides only what it changes.

## Read first

- [contracts](references/contracts.md) — types, tokens, slots, fallbacks.
- [recipes](references/recipes.md) — copyable patterns for parts, pages and skins.
- [verification](references/verification.md) — test names, frame commands and checks.
- `internal/app/ui_skin.go` — the app-to-engine seam: `skinOf`, `styleOf`, `pages`, `env`, `pageEnv`.
- `internal/app/ui_scene.go` — `pageEnv` and the scene builders.
- `internal/skin/skin.go` — registry, tokens, capabilities, fallback.
- `internal/skin/style.go` and `internal/skin/page.go` — the two drawing contracts.
- `internal/skin/classic/style.go` and `internal/skin/classic/home.go` — default implementations.
- `internal/skin/milk/skin.go` — a real skin with tokens, a few overrides and a phone frame.
- `AGENTS.md` — test rules; run the wrapper, not plain `go test`.

If this skill and the code disagree, trust the code and update the skill in the same change.

## Mental model

```
app state / network
      │
      ├── scene.Xxx              pure data: words, pictures, actions
      │
      └── skin.Env  ──►  skin.Pages.Xxx(e, scene)   whole page
                       skin.Style.Part(e, data)   one part
                              │
                              ├── classic: default drawing
                              └── skin:     overrides only what differs
```

- `scene` carries no app state and no network. A skin asks for behavior with a `scene.Action`; the app runs it through `e.Do` and returns a `scene.Receipt`.
- `skin.Env` is everything a drawing needs: `Tokens`, `Type`, `Shape`, `Motion`, `Platform`, `Traits`, `Abilities`, `Page`, `Shell`, icons, covers, playback helpers and `Do`.
- `classic` is not a registered skin id. It is the default `Style` and `Pages`. `native` is the registered fallback skin; `skin.Lookup` returns it for `"system"`, an empty id, or an unknown id.
- `skin.Merge`, `skin.MergePages` and `skin.MergeShell` fill nil/zero fields from classic. A skin may be tokens only and still get a complete app.

## Non-negotiables

1. **No skin ids in `internal/app`.** Do not write `if a.skinOf().ID == "milk"`. Ask the skin's fields or capabilities instead: `KeepsMaterial`, `PaintsSurfaces`, `Abilities`, `e.Platform`, or a `Style`/`Pages` slot. `TestNoSkinChecksInApp` enforces this.
2. **Behavior is an action, not a closure.** Scene data says `scene.Action{Kind: scene.Open, Target: ...}`; the skin calls `do(e, action)`, which delegates to `e.Do`. Do not call app methods or hold `ui.Element` in a skin.
3. **Nil means classic.** A new skin overrides only the parts it changes. Do not copy the classic implementation to make a small variation.
4. **The app owns state, loading, errors and commands.** A skin draws `Loading`, `Error`, `Retry`, `Command.Pending` and `Receipt`; it never starts a request itself.
5. **Use tokens, not hex.** Read `e.Tokens` (already resolved). Use `SurfaceAt` for elevation. Do not put `ui.Hex` in a view.
6. **Use the page frame.** Read `e.Page` for insets, padding, marks, list state, narrowness and heading sizes; read `e.Shell` for window measures. Do not recompute the window.
7. **Stable identity.** Call `e.Key(...)` before stateful children and list rows. A `ui.Element` expires after the build pass.
8. **Accessibility is part of the contract.** Give every focusable control a non-empty `Label`; keep focus rings visible; do not remove keyboard behavior.

## Route by task

| You need | Do this | Details |
|---|---|---|
| Draw an existing scene-backed page | Call `a.pages().Xxx(e, a.xxxScene(...))`; do not hand-build the page in app | [recipes](references/recipes.md) |
| Add a reusable part | Add a typed struct + `Style` field + classic default + `Merge` + contract test | [recipes](references/recipes.md) |
| Move a hand-built page onto the engine | Add `scene.Xxx` + `Pages.Xxx` + classic renderer + app scene builder | [recipes](references/recipes.md) |
| Add a new skin | New package, tokens, partial `Style`/`Pages`, `init` registration, blank import | [recipes](references/recipes.md) |
| Change only colors | Fill `Tokens` (legacy fields or `Roles`); let `Resolve` derive the rest | [contracts](references/contracts.md) |
| Platform material, accent, font | Declare `Capabilities` and read `e.Abilities` | [contracts](references/contracts.md) |
| Grid, shelf, list, narrow page | Use `e.Columns` and `e.Arrange`; read `e.Page.Narrow` | [contracts](references/contracts.md) |
| Verify pixels or behavior | Contract tests, matrix, UI tests, `NM_FRAMES` | [verification](references/verification.md) |

## Recipe: draw a scene-backed page

The app page is thin: guard missing data, set the skeleton, then hand a scene to the skin.

```go
func (a *app) fooPage(c *ui.Context) {
    e := a.pageEnv(c)
    e.Skeleton = func(c *ui.Context) { a.fooSkeleton(c, a.pageShimmer(c)) }
    a.pages().Foo(e, a.fooScene(c, a.fooData))
}
```

The scene builder returns only data and actions:

```go
func (a *app) fooScene(c *ui.Context, d *fooData) scene.Foo {
    return scene.Foo{
        Title:   d.Title,
        Loading: d.loading,
        Retry:   scene.Action{Kind: scene.Retry, Target: scene.Target{Page: scene.PageHome}},
        Rows:    a.fooRows(d),
    }
}
```

The classic renderer owns layout. It reads `e.Page`, uses `e.Style` for parts, and sends clicks through `do`:

```go
func fooPage(e *skin.Env, d scene.Foo) ui.Element {
    p := e.Page
    scroll := ui.Scroll(e.Key("foo")).TrackScroll(p.Scroll).Grow(1).
        Padding(p.Top+p.Gap, p.Inset, p.Bottom+32, p.Inset)
    scroll.Children(func() {
        e.Style.Heading(e, skin.Heading{Title: d.Title, Size: p.Heading})
        for _, row := range d.Rows {
            e.Key(row.Key)
            if e.Style.UserRow(e, skin.UserRow{Name: row.Name, Signature: row.Sub}).Clicked() {
                do(e, row.Open)
            }
        }
    })
    return scroll
}
```

Use `a.pageEnv(c)` when the page needs `Page`/`List`/`Marks`; use `a.env(c)` for an individual part. `pageEnv` sets `Style`, `Page`, `Do`, `Bars`, `DailyCard`; the app's `pages()` and `styleOf()` already merge classic.

## Recipe: add a Style part

1. Define a small typed struct next to `Style` in `internal/skin/style.go`; carry display data and a `scene.Action`, never a callback.
2. Add the field to `Style`, e.g. `Foo func(*Env, Foo) ui.Element`.
3. Implement the classic default in `internal/skin/classic/`, and add it to `classic.Default()`.
4. Add the field to `skin.Merge` so a skin can override it.
5. Add the name to `TestStyleMergesEveryPart` (the list is explicit; a new slot otherwise silently stays untested).
6. In the app, call `a.styleOf().Foo(a.env(c), data)`; handle `Clicked()` with `do(e, action)`.
7. Give the control a label and a stable key.

## Recipe: add a page

1. Add a pure data type to `internal/scene` if no existing scene fits.
2. Add the page to `skin.Pages`, `skin.MergePages`, `classic.DefaultPages()` and `TestPagesMergeEveryPage`.
3. Write the classic renderer under `internal/skin/classic/`. Use `e.Style` for parts; do not duplicate their drawing.
4. Add the app scene builder in `internal/app/ui_scene.go` (or the page's own file) and call `a.pages().Foo(...)` from the thin app page.
5. Add a matrix case in `internal/app/skin_matrix_test.go` so every registered skin draws it in light and dark.
6. Keep loading, empty, error, retry and command states in the scene; do not special-case a skin.

## Recipe: add a skin

1. Create `internal/skin/<id>/` with `const ID = "<id>"`.
2. Write `Light` and `Dark` tokens. Fill legacy fields or `Roles`; `Resolve` fills the rest. Mark the dark tokens `Dark: true`.
3. Create a `skin.Skin` with `ID`, `Name`, `Hint`, tokens and only the `Style`/`Pages` overrides you need. Set `KeepsMaterial` only when the skin keeps platform surfaces and just tints the accent.
4. Register it in `init()` with `skin.Register`. A duplicate or empty id panics.
5. Add the package as a blank import in `internal/app/ui_skin.go` (and in tests if they need the registry). The settings picker lists `skin.All()` automatically; never edit a hard-coded list.
6. Set `Shell.Window` and `Shell.SettingsWindow` if the skin paints its own surfaces, so the native window does not flash the system gray.
7. The matrix tests pick up the new skin automatically. Add a custom frame test only for a visual that the generic matrix cannot judge.

A token-only skin is valid and encouraged:

```go
skin.Register(skin.Skin{
    ID: "paper", Name: "Paper", Hint: "warm paper",
    Light: skin.Tokens{Roles: skin.Roles{Primary: ui.Hex("#..."), OnPrimary: ui.Hex("#...")}},
    Dark:  skin.Tokens{Dark: true, Roles: skin.Roles{...}},
})
```

It still gets classic's `Style`, `Pages` and `Shell`; only its colors and any explicit overrides change. Do not add a second registration or a second settings row.

## Tokens and capabilities

- `Tokens.Resolve()` makes `Roles` and the legacy fields aliases; a set role wins. It derives `Faint`, `Hairline`, `Hover`, `Press`, `Sheet`, `Scrollbar`, `CardShade` and the remaining roles when omitted.
- `Tokens.Apply(t)` paints every theme color; `Tokens.Tint(t)` changes only the accent. The app chooses by `KeepsMaterial` and phone/desktop; a skin should not call either.
- `SurfaceAt(level)` is the surface tinted for Material elevation 0–5. Use it for raised cards, sheets and popovers.
- `Capabilities.Material` is strongest first, e.g. `{Blurred, Translucent, Solid}`. `Skin.Abilities` picks the first the platform can draw. Empty capabilities keep the platform material, no dynamic accent and the platform font.
- `Abilities.Accent` is set only when `DynamicColor` is true and the platform has an accent. `Abilities.Font` is the first requested family the platform has.
- `KeepsMaterial: true` means the app's native surfaces stay; the skin only tints. `PaintsSurfaces()` is its inverse. A phone always applies the full tokens; the app keeps the platform accent in sync for a material-keeping skin.

## Layout, type, shape, motion

- Use `e.Columns(min)` for card widths and `e.Arrange(skin.Arrangement{Flow: skin.FlowGrid|FlowShelf|FlowList, ...})` for grids, one-row shelves and stacked lists. `FlowGrid` folds by `Min` or `Columns`; `e.Page.Narrow` means one column.
- `Page` carries `Top`, `Bottom`, `Gap`, `Pad`, `Inset`, `Side`, `Heading`, `Section`, `SectionTop`, `Scroll`, `List`, `TrackScroll`, `MarkStart`, `MarkEnd`, `UnderBars` and `Compact`. Do not invent new window padding.
- `TypeScale` and `TextStyle` apply a skin's type; zero fields fall back to the part's own. `Shape.Radius` / `Shape.Cut` replace corners; `Motion.HoverOr` etc. keep classic when nil.
- `Skin.Icons` replaces app glyphs; `Skin.Icon` is only the settings preview. `Skin.Artwork` is the empty-state figure. `e.Icon`, `e.Cover`, `e.Thumb`, `e.Backdrop` and `e.PlayIcon` are the app-owned primitives.

## Verification

Run the wrapper; plain `go test` misses the local MyGo patches.

```bash
scripts/with-mygo-fix.sh go test ./internal/skin/... -count=1
scripts/with-mygo-fix.sh go test ./internal/app -run 'TestSkinMatrix|TestDesktopTheme|TestMilkTheme|TestNoSkinChecksInApp' -count=5
scripts/with-mygo-fix.sh go test ./internal/... -count=1
```

- New UI test: run with `-count=5`; fix or delete flaky tests, never retry them.
- Visual review: set `NM_FRAMES=/tmp/mf-frames` and run the matrix or `TestDesktopMilkFrames`; compare PNGs against the baseline, excluding known clock/shimmer phases.
- Update `TestStyleMergesEveryPart`, `TestPagesMergeEveryPage`, `TestShellMergesEverySize` when the contract grows. The style list is 40 non-optional slots; `Brand` is optional.
- Keep `TestTokensOnlySkinFallsBackToClassic` passing: a skin with only tokens must still get classic parts, pages and shell.
- Keep `TestSkinTextContrast` and `TestSkinFocusRingIsVisible` passing: new colors are not exempt from readability or focus.
- Do not add a test that only repeats labels or defaults. Test behavior, geometry, coverage, contrast, or a regression.

## Pitfalls

- Adding a `Style` field but forgetting `Merge`, `classic.Default()`, or the contract list.
- Adding a `Pages` field but forgetting `MergePages` or `DefaultPages()`.
- Registering a skin but not blank-importing it; the picker then never sees it.
- Checking `skinOf().ID` in app code; use capabilities or a slot.
- Copying classic's page into a new skin; override a part instead.
- Drawing with `ui.Hex` or `ui.Theme` fields instead of `e.Tokens`.
- Recomputing padding from window size instead of reading `e.Page`.
- Storing `ui.Element` or `*ui.Context` in skin/app state across frames.
- Using wall-clock phases in frame tests; use `ui.TesterOptions{Now: ...}` when comparing pixels.
- Updating visuals without updating the matrix, the contract test, or this skill's references.

For exact fields, read [contracts](references/contracts.md). For copyable code, read [recipes](references/recipes.md). For test names and frame commands, read [verification](references/verification.md).
