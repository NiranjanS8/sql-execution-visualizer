# Design system

## Direction: Instrumented Workbench

A technical workspace modelled on database consoles, code editors, and node-based debugging tools. The distinguishing element is a calm execution canvas holding compact operator cards. Everything around the graph stays quiet so the graph and the data remain the focus.

### Alternatives considered

| Direction | Description | Why it was rejected |
| --- | --- | --- |
| **Instrumented Workbench** (chosen) | Dark-first, dense, neutral surfaces, monospace technical metadata, restrained per-operator accents | — |
| Notebook Canvas | Light, document-first, cell-per-query, closer to a Jupyter notebook | Optimises for narrative and reproducibility, not for reading a plan. An operator graph inside a scrolling document has no stable home, and dense result grids fight the prose layout. |
| Dashboard Console | Card-based metrics above a chart area, light default | Encourages oversized metric cards and summary-first reading. QueryLens's value is the operator-level detail; a dashboard hierarchy buries it. |

### Rationale

The product's job is to make execution observable. That argues for a workbench: a persistent shell, a stable explorer, and a large canvas that belongs to the graph. Dark-first is not decoration — it keeps a glowing operator selection and coloured operator families legible against low-luminance chrome, which is exactly the signal users scan for.

## Colour tokens

Implemented in `frontend/src/styles/tokens.css`. Components never use raw hex; they use the semantic names below.

| Token | Dark | Light | Use |
| --- | --- | --- | --- |
| `canvas` | `#0D1117` | `#F5F7FA` | Application background |
| `panel` | `#141A22` | `#FFFFFF` | Sidebars, bars, cards |
| `elevated` | `#1B2430` | `#FBFCFD` | Pills, inputs, raised rows |
| `hover` | `#222D3A` | `#EEF2F7` | Hover surface |
| `line` | `#2B3745` | `#DBE1EA` | Default border |
| `line-strong` | `#3A4859` | `#BCC6D4` | Separators, scrollbar thumb |
| `ink` | `#E6EDF3` | `#0F1620` | Primary text |
| `ink-muted` | `#9AA8B7` | `#4A5768` | Secondary text |
| `ink-faint` | `#718096` | `#6A7787` | Labels, metadata |
| `accent` | `#82A9FF` | `#2C5FD0` | Focus, primary action, selection |
| `success` | `#39C995` | `#0D7A56` | Completed, connected |
| `warning` | `#E8B45B` | `#8A5A05` | Truncation, caution |
| `danger` | `#F07878` | `#B02A22` | Failure, invalid input |

### Operator families

| Operator | Dark | Light |
| --- | --- | --- |
| Scan | `#6EA8FE` | `#1F5FBF` |
| Filter | `#E8B45B` | `#8A5A05` |
| Projection | `#A78BFA` | `#6B3FD4` |
| Join | `#4FD1C5` | `#0F6F68` |
| Aggregate | `#F472B6` | `#A8266B` |
| Sort / Limit | `#94A3B8` | `#4C5A6B` |
| Output | `#39C995` | `#0D7A56` |
| Failed | `#F07878` | `#B02A22` |

Colour is never the only signal. Every operator node carries its name and an icon; every status carries a text label.

## Typography

| Role | Stack | Size / weight |
| --- | --- | --- |
| UI text | Geist → Inter → system sans | 14px base, 1.5 line height |
| Section labels | same | 10px, 500, uppercase, `0.08em` tracking |
| SQL and identifiers | Geist Mono → IBM Plex Mono → Cascadia Code → Consolas | 13px |
| Metrics and counts | monospace | 13px |
| Page title | sans | 20px, 600, tight tracking |

Fonts resolve locally. No webfont is fetched, so the app works offline and cannot flash unstyled text.

## Spacing, radius, elevation

- Spacing scale: 4px increments (`1`, `2`, `3`, `4`, `6`, `10`).
- Radius: 4px (`xs`), 6px (`sm`), 8px (`md`), 12px (`lg`).
- Borders carry structure. Shadows appear only on floating surfaces (dialogs, menus, minimap).
- Hairline dividers are produced with `gap-px` over a `bg-line` container rather than borders, so adjacent cells never double up.

## Themes

`dark` (default), `light`, `system`. The preference persists in `localStorage` under `querylens.theme` and is applied as `data-theme` on `<html>`. Editor font size and line wrapping persist separately under `querylens.editor`. Both are browser-local; neither is sent to the API. The **Settings** dialog is the single place to change them.

Light is designed, not inverted: paper-toned canvas, pure white panels, and accents darkened until they hold 4.5:1 against light surfaces.

## Component inventory

| Component | Layer | Status |
| --- | --- | --- |
| `Button` | ui | Built — Phase 0 |
| `Badge` | ui | Built — Phase 0 |
| `ThemeToggle` | ui | Built — Phase 0 |
| `AppShell` | layout | Built — Phase 0 (top bar, main, status strip) |
| `TopBar` | layout | Built — Phase 0 |
| `StatusStrip` | layout | Built — Phase 0 |
| `ConnectionStatus` | feedback | Built — Phase 0 |
| `HealthPanel` | feature | Built — Phase 0 |
| `ResizablePanelGroup` | layout | UI Phase B |
| `ExplorerSidebar` | layout | UI Phase B/C |
| `InspectorPanel` | layout | UI Phase B |
| `Tabs` | ui | UI Phase B |
| `Dialog` | ui | Built — Phase 2 (import), extended UI Phase G (focus trap, focus restore, unique title ID, entrance motion) |
| `SqlEditor` | feature | Built — Phase 8, extended Phase 12 (CodeMirror 6, schema-aware completion), UI Phase G (live font size and wrapping) |
| `QueryWorkbench` | feature | Built — Phase 8, extended Phase 12 (editor, run/cancel, examples, history, split output), UI Phase G–H (responsive metadata) |
| `QueryResults` | feature | Built — Phase 8, extended Phase 12 (summary, stale/error/empty states, CSV copy/download) |
| `TabButton` | ui | Built — Phase 9 (shared output and detail tabs) |
| `DataGrid` | data | Built — Phase 8 (shared by table preview and results) |
| `ExecutionGraph` | feature | Built — Phase 9 (React Flow canvas, fit/reset, minimap above 12 nodes) |
| `OperatorNode` | feature | Built — Phase 9, extended Phase 11 (aggregate family) |
| `OperatorInspector` | feature | Built — Phase 9, extended Phase 10–11 (metrics, configuration, schemas, per-input bounded samples, errors) |
| `OperatorList` | feature | Built — Phase 9 (accessible alternative, backend pre-order with depth indentation) |
| `QueryHistoryDialog` | feature | Built — Phase 12 (session runs, load/rerun, clear) |
| `SettingsDialog` | feature | Built — UI Phase G (theme, editor preferences, limits, shortcuts, about, reset) |

## Interaction states

Every interactive surface defines: default, hover, focus-visible, active, disabled, loading, empty, error.

| Surface | Loading | Empty | Error |
| --- | --- | --- | --- |
| Health check | `checking` label, muted dot | n/a | Red label, message, start command |
| Dataset list | Skeleton rows | "No datasets yet" + import action | Retry with message |
| Result grid | Row skeleton, header preserved | "Query returned no rows" | Last good result, marked stale |
| Execution graph | Node placeholders | "No plan — query did not execute" | Failed node in red, message in inspector |

## Motion

Transitions are 120–160ms and only communicate state: node selection, panel open/close, hover, spinner during fetch. Dialogs fade in over 120ms and their panel fades and lifts over 140ms. Graph edges do not animate continuously. `prefers-reduced-motion` collapses all durations to near zero, including the dialog entrance.

## Graph theming

React Flow ships its own CSS layer. `globals.css` declares `@layer theme, base, xyflow, components, utilities;` before the Tailwind import so React Flow's defaults sit below QueryLens utilities. The graph is then themed through React Flow's CSS variables (`--xy-edge-stroke`, `--xy-minimap-background-color`, `--xy-controls-button-*`) mapped onto the same `--ql-*` tokens as the rest of the app. Components never override React Flow internals with raw colours.

## Responsive behaviour

| Width | Layout |
| --- | --- |
| ≥1024px | Explorer is a 260px side column; workbench sits beside it; split output is side by side |
| 640–1023px | Explorer stacks above the workbench, capped at `38vh`; split output stacks |
| <640px | Same stacked layout; editor row is 160px; run ID, operator count, and connection label collapse to accessible names |

## Accessibility commitments

- Keyboard reachable controls with visible focus rings.
- Dialogs focus their panel on open, trap Tab inside, restore focus to the opener on close, and close on Escape.
- Icon-only buttons carry `aria-label` and a `title`.
- Status changes announce through `aria-live="polite"`.
- Tables use real `<th>` elements with scope.
- The execution graph always has a list-view equivalent.
- Minimum contrast 4.5:1 for text, 3:1 for graphical objects.
- Layout remains usable at 200% zoom.
- `prefers-reduced-motion: reduce` removes entrance and transition motion, not state changes.

Evidence and open checks are recorded in [visual-qa.md](visual-qa.md).
