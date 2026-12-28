# tiven Design System: Graphite & Amber

Version: 1.0
Status: Active
Aesthetic: Precision native desktop instrument (matte neutral surfaces, 1 px borders, restrained amber accent)

## 1. Core Principles

### 1.1 The 90/10 Rule
- **90% monochrome hierarchy:** `Canvas`, `Sunken`, `Surface`, `Elevated`, `Border`, and neutral typography carry structure and reading order.
- **10% amber accent (strictly targeted):**
  - Dark: `#E59A38` (hover `#F0AE52`, active `#C98124`, text `#111214`).
  - Light: `#B86B14` for active indicators/focus ring/links; `#9E5A0E` for filled primary controls with `#FDFCF9` text (WCAG AA >= 4.5:1).
- Allowed accent placements: one primary CTA per view, active tab or selected row indicator, text caret, and the 2 px keyboard focus ring.
- Never scatter accent across passive icons, neutral badges, section headings, or full-bleed backgrounds.

### 1.2 Native Desktop Density
- **Spacing grid:** 4 px base unit (`4 / 8 / 12 / 16 / 20 / 24 px`).
- **Control heights:** 28 px compact buttons/tabs/rows, 32 px standard inputs/selects/primary actions, 36 px CSD `WindowBar`.
- **Input depth:** `TextInput`, `TextArea`, `Search`, and `CodeEditor` use `Sunken` (darker than `Surface` in Dark, recessed warm paper in Light).
- **Flat surfaces:** zero decorative gradients on buttons, cards, rows, or window bars. Separation relies on surface value step plus 1 px borders.

### 1.3 Glass by Function Only
- Kawase / frosted `Glass` is reserved strictly for floating overlays (`CommandPalette`, `ContextMenu`, `Toast`, floating `Select` menu) and the explicit Glass showcase.
- Regular cards, tables, panels, and toolbars remain opaque matte surfaces.

### 1.4 Geometry & Typography
- **Corner radii:**
  - `4 px`: badges, chips, table rows, inline code pills
  - `6 px`: buttons, inputs, tabs, dropdowns, toggles
  - `8 px`: panels, cards, editor containers
  - `10 px`: floating overlays (`CommandPalette`, `ContextMenu`, `Toast`)
- **Focus ring:** crisp `2 px` outline (`FocusRing`) offset outside interactive bounds during keyboard navigation (`Tab` / `Shift+Tab`).
- **Typography:**
  - UI Sans (`core.FontSans` / `core.FontBold`): 12 px dense metadata/tabs, 13 px controls/inputs/body, 14 px section headers, 16 px view titles.
  - Monospace (`core.FontMono`): 12 px `CodeEditor` / telemetry / numeric columns.

## 2. Color Tokens (`core.ThemePalette`)

### 2.1 Surfaces, Borders & Text

| Token | Dark (Graphite) | Light (Warm Paper) | Purpose |
|---|---|---|---|
| `BgTop` / `BgBot` (`Canvas`) | `#111214` | `#F4F3EF` | Root window background |
| `Sunken` | `#0C0D0F` | `#EFEDE7` | Recessed input, search, and code wells |
| `Surface` / `SurfaceBot` | `#181A1D` | `#FDFCF9` | Primary cards, panels, dialogs |
| `SurfaceHeader` / `Elevated` | `#202327` | `#ECEAE4` | Table headers, hover surfaces, popovers |
| `SurfaceSub` | `#141619` | `#F0EEE9` | Tab rails, secondary wells, chart plot |
| `Border` | `#2B2F36` | `#D4D0C6` | Primary 1 px container/control border |
| `BorderSub` | `#22252B` | `#E3DFD7` | Subtle dividers and grid lines |
| `TextPrimary` | `#F2F3F5` | `#18191B` | Primary headings, labels, input text |
| `TextSecondary` | `#B4B9C2` | `#474A50` | Body copy, table cells, inactive tabs |
| `TextMuted` | `#8A919C` | `#5E626A` | Metadata, line numbers, captions |
| `InputPlace` | `#8A919C` | `#5E626A` | Input placeholder text (WCAG AA safe) |

### 2.2 Accent, Focus & Selection

| Token | Dark | Light | Purpose |
|---|---|---|---|
| `Accent` | `#E59A38` | `#B86B14` | Active borders, caret, active indicator |
| `AccentFill` | `#E59A38` | `#9E5A0E` | Filled primary button/tab background |
| `AccentHover` | `#F0AE52` | `#B86B14` | Hovered primary control |
| `AccentActive` | `#C98124` | `#82490A` | Pressed primary control |
| `AccentText` | `#111214` | `#FDFCF9` | Foreground on filled accent |
| `FocusRing` | `#E59A38` | `#B86B14` | 2 px keyboard focus outline |
| `SelectionBg` | `rgba(#E59A38, 0.30)` | `rgba(#B86B14, 0.22)` | Text and row selection tint |

### 2.3 Semantic Status

| Token | Dark | Light | Purpose |
|---|---|---|---|
| `Success` | `#3FB978` | `#217A4B` | Passing checks, active status |
| `Warning` | `#E5A938` | `#A8640B` | Warnings, degraded thresholds |
| `Danger` | `#E55B5B` | `#C43B3B` | Errors, destructive actions |
| `Info` | `#6BA6D6` | `#2B6794` | Informational notices |
| `OnStatus` | `#111214` | `#FDFCF9` | Text on filled status badges/buttons |
| `OnDanger` | `#111214` | `#FDFCF9` | Text on filled danger button |

### 2.4 Warm `CodeEditor` Syntax Tokens

| Token | Dark | Light | Token Class |
|---|---|---|---|
| `EditorBg` | `#0C0D0F` | `#EFEDE7` | Editor canvas (`Sunken`) |
| `EditorGutter` | `#121417` | `#E6E3DC` | Line-number gutter |
| `EditorActiveLine` | `#1A1D22` | `#E5E1D8` | Active cursor line |
| `SyntaxKeyword` | `#E59A38` | `#9E5A0E` | Control flow, declarations |
| `SyntaxType` | `#C8B08A` | `#6E542B` | Built-in and named types |
| `SyntaxString` | `#8DC289` | `#2D6E3B` | String and rune literals |
| `SyntaxComment` | `#7A818C` | `#666A72` | Line and block comments |
| `SyntaxNumber` | `#D98A6C` | `#A64628` | Numeric constants |
| `SyntaxPlain` | `#E6E8EC` | `#1F2124` | Identifiers and punctuation |

### 2.5 Floating Overlays & Glass

| Token | Dark | Light | Purpose |
|---|---|---|---|
| `GlassTint` | `rgba(#181A1D, 0.86)` | `rgba(#FDFCF9, 0.88)` | Frosted overlay base tint |
| `GlassSheen` | `rgba(#FFFFFF, 0.08)` | `rgba(#FFFFFF, 0.35)` | Subtle top specular highlight |
| `GlassBorder` | `#363B44` | `#C9C4B8` | Crisp rim around floating overlays |
| `ShadowColor` | `rgba(#000000, 0.45)` | `rgba(#18191B, 0.16)` | Elevation shadow for floating layers only |
| `OverlayScrim` | `rgba(#000000, 0.55)` | `rgba(#18191B, 0.30)` | Modal backdrop dimmer |

## 3. Component Mapping Rules
- **Buttons:** Primary uses `AccentFill` + `AccentText` (max 1 per view). Secondary uses `SecBg1` + `SecBorder` + `SecText`. Ghost is transparent with `Elevated` hover. Danger uses `Danger` + `OnDanger`.
- **Inputs (`TextInput`, `TextArea`, `Search`):** `Sunken` fill, 1 px `Border` (transitions to `Accent` when focused), `2 px` `FocusRing` on keyboard focus.
- **DataTable:** Solid `Surface` body, `SurfaceHeader` header row, `BorderSub` row rules, restrained `SelectionBg` active row.
- **CommandPalette / ContextMenu / Toast:** Floating `Glass` surface with `ShadowColor`, `GlassBorder`, `10 px` radius.
- **CodeEditor:** `EditorBg` (`Sunken`), `EditorGutter`, warm syntax tokens above, no neon cyan/magenta.
- **Widgets invariant:** Zero hardcoded hex color literals (`0x[0-9A-Fa-f]{6,8}`) inside non-test `pkg/widgets/*.go` files. Enforced by `TestNoHardcodedHexInWidgets`.
