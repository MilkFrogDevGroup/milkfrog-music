# Contracts reference

This is the field-level map of the engine. The source of truth is the code; use this page to find the right contract quickly.

## Package boundaries

```
internal/app
  ├── internal/scene      pure data + actions
  ├── internal/skin       contracts, tokens, registry, Env, primitives
  └── internal/skin/classic   default Style + Pages
      internal/skin/milk      reference skin
```

- `internal/scene` must not import `internal/app`, and must not fetch, play, or hold view state.
- `internal/skin` must not import `internal/app`; skins receive app-owned primitives through `Env`.
- `internal/app/ui_skin.go` is the seam. `internal/app/ui_scene.go` builds scenes and the page `Env`.

## `skin.Skin`

```go
type Skin struct {
    ID, Name, Hint string
    KeepsMaterial  bool
    Icon           *ui.SVG
    Icons          map[Icon]*ui.SVG
    Artwork        *ui.Bitmap
    Style          Style
    Pages          Pages
    Type           TypeScale
    Shape          Shape
    Motion         Motion
    Shell          Shell
    Capabilities   Capabilities
    Light, Dark    Tokens
}
```

- `ID` is the persisted settings value. It must be unique; `Register` panics on an empty or duplicate id.
- `Name` and `Hint` are the settings row.
- `KeepsMaterial` keeps the platform's native surfaces and translucency and tints only the accent. A skin that paints its own surfaces leaves it false.
- `Icon` is the settings preview; `Icons` replaces app glyphs used by `e.Icon`. They are separate.
- `Artwork` is the figure for an empty state; a nil uses the app's mark.
- `Light`/`Dark` are resolved by `Skin.Tokens(t)`: dark when `t == nil` or `t.Dark`, otherwise light.
- `Style`, `Pages`, `Type`, `Shape`, `Motion`, `Shell` all fall back when zero/nil.

`native` is registered by `internal/skin/native.go` with `KeepsMaterial: true`. `skin.Lookup` returns it for `"system"`, `""`, or an unknown id.

## `skin.Tokens`

```go
type Tokens struct {
    Dark bool
    BG, Sidebar, Sheet ui.Color
    Text, Muted, Focus, Faint, Hairline ui.Color
    Hover, Press, Accent, OnAccent, CardShade, Selected ui.Color
    Danger, Warning, Success ui.Color
    Inverse, InverseText, Scrim, Scrollbar ui.Color
    HoverAlpha, PressAlpha float32
    Radius, Spacing, FocusRingWidth, FocusRingOffset, ScrollbarWidth float32
    Roles Roles
    Elevation [6]float32
}
```

Semantics:

- `BG` is the page background; `Sidebar` is under the sidebar where no material shows; `Sheet` is a drawer over a dark page.
- `Text`/`Muted`/`Faint` are the text ladder; `Hairline` is a line; `Selected` is text on an accent-tinted row (use it when the accent itself is not legible as text).
- `Hover`/`Press` are resolved fills for a control; `HoverAlpha`/`PressAlpha` are state-layer strengths over a surface.
- `Accent`/`OnAccent` are the primary pair. `Danger`/`Warning`/`Success` are semantic, not decorative.
- `Inverse`/`InverseText` are tooltip/toast surfaces. `Scrim` dims modals/sheets.
- `Radius`, `Spacing`, `FocusRingWidth`, `FocusRingOffset` and `ScrollbarWidth` are design constants; zero values are filled by `Resolve`/theme defaults.
- `Elevation` is the surface-tint strength at Material levels 0–5.

### `Tokens.Resolve`

`Tokens.Resolve()` returns a complete palette. It:

1. Pairs roles with legacy aliases: `Primary↔Accent`, `OnPrimary↔OnAccent`, `Surface↔BG`, `OnSurface↔Text`, `SurfaceVariant↔Sidebar`, `OnSurfaceVariant↔Muted`, `Outline↔Hairline`, `Error↔Danger`, `InverseSurface↔Inverse`, `InverseOnSurface↔InverseText`, `Scrim↔Scrim`.
2. Gives a set role priority; otherwise fills the role from the legacy field.
3. Derives `Focus` (from `Muted`), `Selected` (from `Accent`), `Faint` (muted at .72), `Hairline` (muted at .18), `Hover` (text at .04), `Press` (text at .08), `Sheet`, `Scrollbar`, `CardShade`, `HoverAlpha`, `PressAlpha` when omitted.
4. Fills the remaining roles (`Secondary`, `Tertiary`, containers, `OnError`, `SurfaceTint`, `OutlineVariant`) from the palette.
5. Supplies the Material elevation curve `{0, .05, .08, .11, .12, .14}` when every entry is zero.

Do not call `Resolve` inside a view loop for a constant palette; the app already hands `e.Tokens` resolved. `Skin.Tokens`, `Apply` and `Tint` resolve internally.

### `Tokens.Apply` / `Tint` / `SurfaceAt`

- `Apply(t *ui.Theme)` writes every color, focus ring, radius, spacing and scrollbar metric onto the theme.
- `Tint(t *ui.Theme)` writes only accent, on-accent, accent states and selection. The app uses it when a skin keeps platform material.
- `SurfaceAt(level int) ui.Color` returns `BG` mixed with `Roles.SurfaceTint` by `Elevation[level]`. Level 0 is the page; negative clamps to 0; above 5 clamps to 5.

## `skin.Roles`

Material-style semantic palette:

```text
Primary / OnPrimary / PrimaryContainer / OnPrimaryContainer
Secondary / OnSecondary / SecondaryContainer / OnSecondaryContainer
Tertiary / OnTertiary / TertiaryContainer / OnTertiaryContainer
Error / OnError / ErrorContainer / OnErrorContainer
Surface / OnSurface / SurfaceVariant / OnSurfaceVariant
Outline / OutlineVariant
InverseSurface / InverseOnSurface
Scrim / SurfaceTint
```

A skin may fill only roles. `Resolve` writes them back into the legacy fields so classic views keep working.

## Capabilities and abilities

```go
type Capabilities struct {
    Material     []Material   // strongest first
    DynamicColor bool
    Fonts        []string
}

type PlatformCapabilities struct {
    Material Material
    Accent   ui.Color
    Fonts    []string
}

type Abilities struct {
    Material Material
    Accent   ui.Color
    Font     string
}
```

- `Material` is `Solid`, `Translucent`, or `Blurred`.
- `Skin.Abilities(p)` takes the first declared material the platform can draw; if none of the declared materials is supported it falls back to `Solid`. Empty `Capabilities.Material` keeps `p.Material`.
- Dynamic color is used only when `DynamicColor` is true and the platform accent is non-transparent.
- The first requested font family the platform has wins (case-insensitive); empty keeps the platform font.
- `PaintsSurfaces()` is `!KeepsMaterial`. Use it when a popover should take skin colors instead of platform colors.

## `skin.Material` vs `skin.Surface`

- `Material` is an enum for capability negotiation: `Solid`, `Translucent`, `Blurred`.
- `Surface` is the drawing primitive:

```go
type Surface struct {
    Fill        ui.Color
    Blur        float32
    Mask        *ui.LinearGradient
    Grain       float32
    GrainColor  ui.Color
    Border      ui.Color
    BorderWidth float32
    Shadow      Shadow
    Inner       Shadow
}
```

`Surface.PaintMaterial(p, box, radii)` paints blur/fill/grain; `Surface.Apply(el)` adds material, border and shadows. Set the element's radius before `Apply`. Grain is deterministic and does not move between frames.

## `skin.Env`

`Env` is the drawing context. Full declaration: `internal/skin/style.go:63`.

Core fields:

| Field | Use |
|---|---|
| `*ui.Context` | build elements, `Size()`, `Now()`, `Key()`, child scopes |
| `Tokens` | resolved colors and metrics; never hardcode |
| `Type`, `Shape`, `Motion` | skin's type scale, corners, animation |
| `Platform` | `skin.Desktop` or `skin.Phone` |
| `Traits` | platform title bar/window buttons/safe area/command key; use `e.SafeArea()` |
| `Abilities` | resolved material/accent/font |
| `PaintsSurfaces` | skin paints its own surfaces (inverse of `KeepsMaterial`) |
| `Style` | merged style (classic + skin) |
| `Page` | page frame and scroll/list state |
| `Shell` | window measures and window background CSS |
| `Icon` | `func(Icon) *ui.SVG`, skin override then app fallback |
| `PlayIcon` | draws play→pause inside a button |
| `Cover`, `Thumb` | app-owned artwork drawing |
| `Backdrop`, `BackdropArt` | app-owned blurred artwork |
| `DailyCard`, `DailyArt` | app-owned daily card/date art |
| `Account` | app-owned account row; nil leaves it out |
| `PhoneMiniCover` | app-owned mini-player disc |
| `Bars` | bars for the playing row |
| `Skeleton`, `SkeletonCards` | loading placeholders |
| `Foot` | load-more footer / end of a page |
| `Do` | `func(scene.Action) scene.Receipt`; run behavior |
| `QueueView`, `LyricsView`, `WallView` | persistent scroll/drag state for special panes |
| `WallBackdrop`, `WallCover` | wall painting primitives |
| `NowPlayingAccent`, `NowPlaying...` | Now Playing-specific app primitives |

Most `func` fields are optional; check for nil before calling. `Do` is set by `pageEnv`; a direct `Env` in a unit test may leave it nil, which is why classic's `do` checks it.

## `skin.Style`

All slots are `func(*Env, Data) ui.Element` unless noted. `classic.Default()` provides every non-optional slot.

| Slot | Data |
|---|---|
| `Brand` | `Brand` (optional; nil leaves the brand row out) |
| `SearchField` | `Search` |
| `NavItem` | `Nav` |
| `Heading` | `Heading` |
| `Section` | `Section` |
| `PlayButton` | `PlayButton` |
| `PlaylistCard` | `Card` |
| `ChartCard` | `Chart` |
| `TrackRow` | `Track` |
| `Like` | `Like` |
| `Menu` | `(*ui.Menu, scene.Menu)`, returns nothing |
| `Scrubber` | `Scrubber` |
| `PlayerVolume` | `Volume` |
| `NowPlayingVolume` | `Volume` |
| `Collection` | `Collection` |
| `TrackHeading` | `TrackHeading` |
| `Segmented` | `Segmented` |
| `ArtistCard` | `ArtistCard` |
| `AlbumCard` | `AlbumCard` |
| `UserRow` | `UserRow` |
| `PodcastRow` | `PodcastRow` |
| `PodcastHeader` | `PodcastHeader` |
| `Program` | `Program` |
| `UserHeader` | `UserHeader` |
| `MineRow` | `MineRow` |
| `PlaylistRow` | `PlaylistRow` |
| `SettingsBody` | `scene.SettingsBody` |
| `SettingsGroup` | `SettingsGroup` |
| `SettingsRow` | `SettingsRow` |
| `SettingsLink` | `SettingsLink` |
| `PlayerBar` | `scene.Player` |
| `NowPlaying` | `scene.NowPlaying` |
| `Queue` | `scene.Queue` |
| `Lyrics` | `scene.Lyrics` |
| `Stage` | `scene.Stage` |
| `Wall` | `scene.Wall` |
| `Empty` | `string` |
| `Dialog` | `Dialog`, returns nothing |
| `Popover` | `Popover`, returns nothing |
| `Toast` | no data |
| `PhoneSheet` | `PhoneSheet`, returns nothing |

Count: 41 fields; `Brand` is the only optional slot, so the contract test checks 40 non-nil parts after merge.

## `skin.Pages`

| Slot | Signature data |
|---|---|
| `Desktop` | `DesktopPage`; returns nothing |
| `Home` | `scene.Home` |
| `Charts` | `scene.Charts` |
| `Podcasts` | `scene.Podcasts` |
| `Podcast` | `scene.Podcast` |
| `User` | `scene.User` |
| `Daily` | `scene.Daily` |
| `FM` | `scene.FM` |
| `Artist` | `scene.Artist` |
| `Album` | `scene.Album` |
| `Playlist` | `scene.Playlist` |
| `Results` | `scene.Results` |
| `Mine` | `scene.Mine` |
| `Settings` | `scene.Settings` |
| `Phone` | `PhonePage` |
| `PhoneHome` | `scene.PhoneStart` |
| `PhoneNowPlaying` | `PhoneNow` |
| `PhoneCover` | `PhoneCover` |
| `PhoneLyrics` | `PhoneLyrics` |

`DesktopPage` carries `Covered` plus `Sidebar`, `Content`, `PageTop`, `Player`, `NowPlaying` callbacks. A skin decides whether the page under Now Playing is built at all.

`PhonePage` carries `Scene scene.Phone` and `Body func(*ui.Context) ui.Element`. `PhoneNow` carries `Scene scene.PhoneNowPlaying`, `Moving`, `Background` and `Pages`. `PhoneCover` and `PhoneLyrics` carry the app-owned artwork, progress, mode, translation, menu, icons and actions; a skin lays them out.

## `skin.Page`

```go
type Page struct {
    Scroll, TrackScroll *ui.ScrollState
    List                *ui.ListState
    Top, Bottom, Gap    float32
    Pad, Inset, Side    float32
    Narrow              bool
    Heading, Section, SectionTop float32
    Compact             func(title string) bool
    MarkStart, MarkEnd  func(*ui.Context)
    UnderBars           func()
}
```

- `Scroll` is the page scroll; `List` is the row list state; `TrackScroll` is the page scroll a phone list follows.
- `Top`/`Bottom` are under the bars; `Gap` is between the top bar and content; `Pad` is side padding; `Inset` is extra padding a row list keeps beyond its own; `Side` is the sidebar width.
- `Narrow` means one column. Use `e.Columns`; do not compute from window width.
- `MarkStart`/`MarkEnd` report content entering/leaving the bars. Call them at the top and bottom of a scroll/list.
- `UnderBars` tells the app a row list starts under both bars until its marks say otherwise.
- `Compact` says the top bar already names the page, so a phone may drop the duplicate title.

## `skin.Shell`

```go
type Shell struct {
    SidebarWidth, PlayerHeight, PageGap float32
    TopBarHeight, TopEdge               float32
    Window, SettingsWindow              string // CSS light-dark(...)
}
```

`DefaultShell()` is 232 sidebar, 84 player, 12 page gap, 40 top bar, 6 top edge, and the native window colors. A skin that paints its own surfaces should set `Window` and `SettingsWindow` so the native window does not flash a system color.

## Type, shape, motion, platform traits

```go
type TypeScale struct {
    Family string
    Display, Title, Headline, Body, Label, Caption TextStyle
}

type TextStyle struct {
    Size, LetterSpacing, LineHeight float32
    Weight int
}
```

- `TypeScale.Apply(el, role, fallback)` sets family and the step, filling zero fields from fallback.
- `TypeScale.ApplyTheme(t)` writes only the family.
- `TypeRole`: `TypeDisplay`, `TypeTitle`, `TypeHeadline`, `TypeBody`, `TypeLabel`, `TypeCaption`.

```go
type Shape struct {
    Radius float32 // 0 keeps the part's own
    Cut    float32 // 0..0.5 of the shorter side; wins over Radius
}
```

```go
type Motion struct {
    Hover, Press, Overlay, Page *ui.Animation
}
```

Use `Motion.HoverOr`, `PressOr`, `OverlayOr`, `PageOr`; a nil keeps classic. Reduce-motion is handled by MyGo; don't duplicate the switch.

```go
type PlatformTraits struct {
    SystemTitleBar, WindowButtons, TitleBarEdge, SafeArea, CommandKey bool
}
```

Read `e.SafeArea()` and `Traits`; do not test `runtime.GOOS` in a skin.

## Scenes and actions

A scene is plain data. `internal/scene/scene.go` defines:

```go
type Action struct {
    Kind   Kind
    Target Target
    Entry, Revision uint64
    At     time.Duration
    Value  float64
}

type Target struct {
    Page  Page
    ID    int64
    Query string
    Index int
    Program bool
    Song  int64
}
```

- `Action.Valid()` is false for the zero action. A skin should only call `do` for a valid action.
- `Command{Action, Pending, Error}` is an action the app may take time over or fail at. Draw pending/error state; do not start the work.
- `Receipt{Action, Pending, Error, Undo}` is what `e.Do` returns. Use `Undo` if the UI offers a take-back.
- `scene.Page` values: `PageHome`, `PageDaily`, `PageCharts`, `PagePlaylist`, `PageSearch`, `PageFM`, `PageArtist`, `PageAlbum`, `PageUser`, `PagePodcast`, `PagePodcasts`, `PageMine`, `PageSettings`, `PageRadio`.
- `scene.Kind` covers navigation (`Open`), playback (`Play`, `PlayAt`, `PlayTrack`, `PlayList`, `ShuffleList`, `PlayProgram`), transport (`TogglePlay`, `Previous`, `Next`, `Seek`, `CycleRepeat`, `ToggleShuffle`), tabs (`PickTab`, `PickArtistTab`), panes (`OpenNowPlaying`, `OpenComments`, `OpenQueue`, `ShowPane`, `CloseNowPlaying`), queue, likes/follows, settings (`SetSetting`, `PressSetting`, `MoveSetting`), skin (`SetSkin`), radio/FM, and phone (`Back`, `PhoneHome`, `ShowCover`, `ShowLyrics`). Read `internal/scene/scene.go` for the full switch; do not invent a kind.
- `scene.Like` carries `On`, `Enabled` and `Toggle Command`. A heart calls `do(e, like.Toggle.Action)` and draws disabled when `!Enabled`.
- `scene.Menu` / `scene.MenuItem` are menu content; call `e.Style.Menu(e, m, menu)` from a `ContextMenu` callback.

## Merge and fallback

```go
func Merge(base, over Style) Style
func MergePages(base, over Pages) Pages
func MergeShell(base, over Shell) Shell
```

- `Merge` keeps `base` for every nil function in `over`.
- `MergePages` does the same per page.
- `MergeShell` keeps every zero measure and empty string from `base`.
- `classic.Default()` and `classic.DefaultPages()` are the base in the app.
- `skin.Lookup(id)` returns `native` for an unknown id; it does not rewrite settings.
- `skin.All()` returns registered skins, native first. The settings picker iterates it.

## Where app glue lives

- `internal/app/ui_skin.go`: `skinOf`, `shell`, `traits`, `abilities`, `env`, `styleOf`, `pages`, `palette`, `paintTheme`, `themePicker`.
- `internal/app/ui_scene.go`: `pageEnv`, scene builders, `do`.
- `internal/app/ui_settings.go`: `themeChanged` persists and redraws; `appearanceChanged` applies native appearance.
- `internal/skin/classic/style.go`: `Default()`.
- `internal/skin/classic/home.go`: `DefaultPages()`.
