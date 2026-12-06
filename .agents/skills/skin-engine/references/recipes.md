# Recipes

Copy the shape, not the placeholder names. `Foo` below means "use the real scene/type for this page".

## 1. Draw an existing scene-backed page

Keep the app page thin:

```go
func (a *app) userPage(c *ui.Context) {
    d := a.users[a.route.id]
    if d == nil {
        if a.loadingUser[a.route.id] {
            a.userSkeleton(c)
        } else {
            a.centered(c, a.userErr[a.route.id], func() { a.loadUser(a.route.id) })
        }
        return
    }

    e := a.pageEnv(c)
    e.SkeletonCards = func(c *ui.Context) {
        a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 168), 168, false)
    }
    a.pages().User(e, a.userScene(a.route.id))
}
```

Rules:

- `a.pageEnv(c)` sets `Style`, `Page`, `Do`, `Bars`, `DailyCard`; `a.env(c)` is for one part.
- `a.pages()` and `a.styleOf()` already merge classic. Do not call `a.skinOf().Pages` directly.
- The app still guards loading/error, starts requests, and owns the skeleton. The skin only draws the scene.
- If a page has rows, the scene carries the row data and actions; the skin builds the list.

## 2. Add a reusable Style part

### 2.1 Define the data

Next to `skin.Style` in `internal/skin/style.go`:

```go
// Notice is one line the app needs to say, with what pressing it asks for.
type Notice struct {
    Title  string
    Detail string
    On     bool
    Action scene.Action
}
```

Carry display data and actions. Never carry a `func()` or an app pointer.

### 2.2 Add the slot

```go
type Style struct {
    // ...
    Notice func(*Env, Notice) ui.Element
}
```

Add the matching clause to `skin.Merge`:

```go
if over.Notice != nil {
    base.Notice = over.Notice
}
```

### 2.3 Draw the default

In `internal/skin/classic/`:

```go
func notice(e *skin.Env, d skin.Notice) ui.Element {
    b := ui.ButtonBase(e.Context).Label(d.Title).Padding(10, 12, 10, 12)
    b.Background(e.Tokens.Hover).Radius(e.Shape.RadiusOr(10))
    if d.On {
        b.Border(1, e.Tokens.Accent)
    }
    b.Children(func() {
        row := ui.Row(e.Context).Gap(6).AlignItems(ui.Center)
        ui.Text(e.Context, d.Title).FontSize(13).FontWeight(600).TextColor(e.Tokens.Text)
        if d.Detail != "" {
            ui.Text(e.Context, d.Detail).FontSize(11.5).TextColor(e.Tokens.Muted)
        }
    })
    if b.Clicked() && d.Action.Valid() {
        do(e, d.Action)
    }
    return b
}
```

Register it in `classic.Default()`:

```go
return skin.Style{
    // ...
    Notice: notice,
}
```

### 2.4 Add the contract test

In `internal/skin/skin_contract_test.go`, add `"Notice"` to the explicit list in `TestStyleMergesEveryPart`. The test compares each field to nil directly; a typed nil stored in a map would lie.

### 2.5 Use it from the app

```go
func (a *app) noticeBar(c *ui.Context, n noticeData) {
    d := skin.Notice{
        Title:  n.Title,
        Detail: n.Detail,
        On:     n.On,
        Action: scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageSettings}},
    }
    a.styleOf().Notice(a.env(c), d)
}
```

Clicks are handled inside the part through `do`; the app supplies only the action. If the part is interactive, give it a label and a stable key.

## 3. Move a hand-built page onto the engine

1. **Scene.** Add a pure data type to `internal/scene` (or extend an existing one). Include title, subtitle, picture, rows, loading/empty/error flags, retry, and one action per interaction.
2. **Contract.** Add `Foo func(*Env, scene.Foo) ui.Element` to `skin.Pages`; add the clause to `MergePages`; add the function to `classic.DefaultPages()`.
3. **Default drawing.** Write `fooPage` under `internal/skin/classic/`. Use `e.Style` for parts, `e.Page` for insets/marks, and `do(e, action)` for behavior.
4. **App builder.** Add `fooScene` in `internal/app` and a thin `fooPage` that calls `a.pages().Foo`.
5. **Skeleton/error.** Keep them in app or scene; do not add a skin-specific loading path.
6. **Matrix.** Add `foo` to `TestSkinMatrixPages` (or a new matrix) so every registered skin draws it light and dark.
7. **Docs.** If the migration changes a contract or the test matrix, update `references/contracts.md` and `references/verification.md` in the same change.

Classic page skeleton:

```go
func fooPage(e *skin.Env, d scene.Foo) ui.Element {
    p := e.Page
    if d.Error != "" {
        return pageRetry(e, d.Error, d.Retry)
    }
    scroll := ui.Scroll(e.Key("foo")).TrackScroll(p.Scroll).Grow(1).
        Padding(p.Top+p.Gap, p.Inset, p.Bottom+32, p.Inset).
        ScrollbarInsets(p.Top, 0, p.Bottom, 0)
    scroll.Children(func() {
        if p.MarkStart != nil {
            p.MarkStart(e.Context)
        }
        defer func() {
            if p.MarkEnd != nil {
                p.MarkEnd(e.Context)
            }
        }()
        e.Style.Heading(e, skin.Heading{Title: d.Title, Sub: d.Sub, Size: p.Heading})
        for _, row := range d.Rows {
            e.Key(row.Key)
            if e.Style.UserRow(e, skin.UserRow{Name: row.Name, Signature: row.Sub}).Clicked() {
                do(e, row.Open)
            }
        }
        if d.Loading && e.SkeletonCards != nil {
            e.SkeletonCards(e.Context)
        }
        if d.Empty {
            e.Style.Empty(e, "没有内容")
        }
    })
    return scroll
}
```

If the page is a row list, use `ui.List(e.Key("foo"), p.List, len(d.Rows), func(i int) {...})` and call `p.UnderBars()` when rows start under both bars; see `internal/skin/classic/results.go` for the complete pattern. `p.List` is app-owned; a standalone render may fall back to a fresh `ui.ListState`.

## 4. Add a skin

### 4.1 Package and tokens

`internal/skin/paper/skin.go`:

```go
package paper

import (
    "github.com/egoist/mygo/ui"
    "milkfrog-music/internal/skin"
)

const ID = "paper"

var light = skin.Tokens{
    Roles: skin.Roles{
        Primary:   ui.Hex("#8a5a2b"),
        OnPrimary: ui.Hex("#fffaf2"),
        Surface:   ui.Hex("#fbf7ef"),
        OnSurface: ui.Hex("#2d241c"),
        Outline:   ui.Hex("#d8cbb8"),
    },
    Radius: 8,
    Spacing: 4,
}

var dark = skin.Tokens{
    Dark: true,
    Roles: skin.Roles{
        Primary:   ui.Hex("#d7a86e"),
        OnPrimary: ui.Hex("#2a1d10"),
        Surface:   ui.Hex("#1d1914"),
        OnSurface: ui.Hex("#f1e7d8"),
        Outline:   ui.Hex("#4a3d30"),
    },
    Radius: 8,
    Spacing: 4,
}

func init() {
    skin.Register(skin.Skin{
        ID:   ID,
        Name: "纸",
        Hint: "暖纸 · 棕墨",
        Light: light,
        Dark:  dark,
        Shell: skin.Shell{
            Window:         "light-dark(#fbf7ef, #1d1914)",
            SettingsWindow: "light-dark(#fbf7ef, #1d1914)",
        },
    })
}
```

`Resolve` fills the rest: muted/faint/hairline/hover/press, semantic colors, focus, selected, sheet, scrollbar, elevation. You do not have to write every field.

### 4.2 Register the package

Add a blank import to `internal/app/ui_skin.go`:

```go
import (
    // ...
    _ "milkfrog-music/internal/skin/milk"
    _ "milkfrog-music/internal/skin/paper"
)
```

Add the same import to tests that assert the registry (for example `internal/skin/skin_test.go`). The settings picker uses `skin.All()`; there is no separate list to edit.

### 4.3 Override only what differs

```go
Skin: skin.Skin{
    // ...
    Style: skin.Style{
        Notice: notice,
    },
    Pages: skin.Pages{
        User: userPage,
    },
    Icons: map[skin.Icon]*ui.SVG{
        skin.IconPlay: paperPlay,
    },
}
```

Everything else is classic through `Merge`/`MergePages`. Do not copy classic's whole style to change one control.

### 4.4 Material-keeping skin

If the skin should keep the platform's native surfaces and only change the accent:

```go
Skin: skin.Skin{
    KeepsMaterial: true,
    // Light/Dark still need usable accent/on-accent/selected values.
}
```

The app calls `Tokens.Tint` instead of `Tokens.Apply`; a phone still applies full tokens and keeps the platform accent in sync.

### 4.5 Capabilities

```go
Capabilities: skin.Capabilities{
    Material:     []skin.Material{skin.Blurred, skin.Translucent, skin.Solid},
    DynamicColor: true,
    Fonts:        []string{"SF Pro Text", "Inter"},
}
```

Then read `e.Abilities.Material`, `e.Abilities.Accent`, `e.Abilities.Font`. Do not ask the platform again in a part.

## 5. Change colors safely

- Prefer `Roles` for a new design language; fill legacy fields only when a classic part needs a specific alias.
- If both are set, the role wins. Do not set a role and a conflicting alias.
- Use `e.Tokens.Selected` for text on an accent-tinted row; the accent may be a fill, not a legible text color.
- Use `e.Tokens.SurfaceAt(level)` for raised surfaces; do not hand-mix a tint.
- Use `e.Tokens.HoverAlpha`/`PressAlpha` for state layers; do not invent a hover color per part.
- Check `TestSkinTextContrast` and `TestSkinFocusRingIsVisible` after changing a palette.

## 6. Layout

```go
// Cards: fold by minimum width.
e.Arrange(skin.Arrangement{Flow: skin.FlowGrid, Min: 168, GapX: 20, GapY: 28})

// A shelf stays one row, clipping horizontally.
e.Arrange(skin.Arrangement{Flow: skin.FlowShelf, GapX: 12})

// A list stacks, full width.
e.Arrange(skin.Arrangement{Flow: skin.FlowList, GapY: 4})

// Count columns yourself only when the grid is not the right primitive.
cols := e.Columns(168)
```

- `e.Columns(min)` returns 1 when `e.Page.Narrow`.
- Do not read window width to compute padding; read `e.Page` and `e.Shell`.
- On a phone, use `e.SafeArea()` when the skin draws its own bars; do not test the OS.

## 7. Actions and menus

```go
if row.Clicked() && rowData.Open.Valid() {
    do(e, rowData.Open)
}
```

`do` is the classic helper:

```go
func do(e *skin.Env, a scene.Action) {
    if e.Do != nil {
        e.Do(a)
    }
}
```

For a context menu:

```go
row.ContextMenu(func(m *ui.Menu) {
    e.Style.Menu(e, m, tr.Menu)
})
```

For a command with pending/error state:

```go
if d.Toggle.Pending {
    // draw a spinner or disable the control
} else if d.Toggle.Error != "" {
    // draw the error near the control
}
if d.Toggle.Action.Valid() && button.Clicked() {
    do(e, d.Toggle.Action)
}
```

The skin never calls the network, plays a song, or mutates app state directly.

## 8. Phone

A skin's phone frame is a `Pages.Phone` function:

```go
func phone(e *skin.Env, p skin.PhonePage) ui.Element {
    return ui.Column(e.Context).Fill().Children(func() {
        // draw the top bar and p.Scene
        if p.Body != nil {
            p.Body(e.Context) // app-owned page body until that page moves
        }
    })
}
```

A skin can also provide `PhoneHome`, `PhoneNowPlaying`, `PhoneCover` and `PhoneLyrics`. Keep `p.Body` if the page has not moved into the skin; do not reimplement it.

## 9. Debugging a skin

- **Skin not in settings:** no blank import, or `Register` panicked on a duplicate/empty id.
- **Only the accent changed:** `KeepsMaterial` is true; that is the intent for native. Set it false if the skin paints surfaces.
- **A part did not change:** the skin field is nil after merge, or `classic.Default()` does not contain it, or the app calls the app's own helper instead of `styleOf()`.
- **A page did not change:** `Pages.Foo` is nil, `MergePages` is missing the clause, or the app still builds that page by hand.
- **Text is unreadable:** check `Selected`, `OnAccent`, and contrast; do not force a dark text color in the view.
- **Focus disappears:** `Focus` fell back to `Muted`, or the part set `FocusRing(false)`; fix the control, not the test.
- **Test says milk:** `TestNoSkinChecksInApp` found a skin id in app code; replace it with a field or ability.
