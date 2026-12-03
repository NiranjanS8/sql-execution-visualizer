# 0014 — Settings, editor preferences, and visual QA fixes

**Status:** Accepted
**Date:** 2026-12-03
**Phase:** UI Phases G–H

## Context

UI Phase G asks for history, settings, and polish; UI Phase H asks for a browser review across desktop, laptop, tablet, and mobile, a comparison against the design spec, keyboard-only navigation, zoom and reduced-motion checks, empty and large datasets, long identifiers, large graphs, and fixes for the inconsistencies the review finds.

Phase 12 already delivered session query history, CSV export, schema completion, and the split results/plan view. The remaining interface gaps were theme and editor preferences, a single place to read limits and shortcuts, and a set of small-screen layout issues. Phase H found two problems that were not visible in unit tests: the execution graph fitted itself before its hidden pane had a size, and long run identifiers and metadata widened the mobile layout.

## Decision

### Settings is a single dialog, not a preferences page

`SettingsDialog` is opened from the top bar and from the `?` key. It groups five things that share one purpose — explaining or changing the workbench:

- **Appearance:** the existing `dark`, `light`, and `system` theme preference.
- **Editor:** font size and line wrapping.
- **Server limits:** a read-only reference for the default result-row, sample, SQL-length, and timeout limits.
- **Keyboard shortcuts:** the run, cancel, suggestion, and settings keys.
- **About:** the API version reported by the health endpoint, plus **Reset preferences**.

The dialog reuses the existing `Dialog` primitive. It does not become a separate route: settings are small, infrequent, and do not deserve a navigation state.

### Editor preferences are browser-local and live

Font size and line wrapping persist under `querylens.editor` as `{ fontSize, wrap }`. Font sizes are restricted to 12–15px, with 12px and wrapping on as defaults. Invalid stored values fall back to the defaults.

`EditorPreferencesProvider` exposes the values through context. `SqlEditor` applies font size through the `--ql-editor-font-size` CSS variable and wrapping through a CodeMirror `Compartment`, so changing either preference reconfigures the live editor without recreating it and losing cursor position or undo history.

### There is no “reset layout” control

The workbench has no resizable or persisted panel layout yet; UI Phase B's panel splitter is still deferred. A control that claimed to reset a layout that does not exist would be a dead control. The dialog therefore offers **Reset preferences**, which restores the theme and editor preferences to their defaults. Layout reset can return when there is a layout worth resetting.

### Server limits are reference information only

The limits section states the backend defaults and notes that environment variables can override them. The UI cannot change server behaviour, and the dialog does not pretend otherwise. The backend remains the only enforcement point.

### The `?` shortcut is scoped

Pressing `?` without a modifier opens settings only when the event target is not an input, textarea, select, or contenteditable element, and only when no dialog is already open. This keeps `?` usable as text inside SQL and form fields.

### The dialog traps and restores focus

The `Dialog` primitive now:

- focuses the panel on open;
- moves focus from the last focusable element to the first (and back with Shift+Tab), so Tab cannot leave an open modal;
- restores focus to the element that opened it on close;
- uses `useId` for the title, so multiple dialogs cannot collide on an accessible name;
- enters with a 120ms overlay fade and a 140ms panel fade/translate, both disabled by the global `prefers-reduced-motion` rule.

### The execution graph fits after it has a size

The plan pane stays mounted while the Results view is active. React Flow therefore mounted at zero size, and its initial `fitView` had nothing to measure. The graph now:

- wraps the canvas in `ReactFlowProvider`;
- observes its container with `ResizeObserver`;
- waits for `useNodesInitialized` and a non-zero container size before calling `fitView` once;
- keeps the one-time flag so a user's later pan and zoom survive tab switches.

Fit view and reset layout remain explicit controls.

### Small-screen metadata is secondary

Phase H fixes are deliberately narrow:

- the dataset explorer is capped at `38vh` on small screens and becomes a side panel at `lg`;
- the editor row is 160px on small screens and 220px from `sm`;
- the connection label and Settings text collapse to their accessible name on the smallest widths;
- the run identifier and operator count are hidden below `sm` rather than widening the page;
- the workbench section and the output area are allowed to shrink, so the page never scrolls horizontally.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| A separate settings route | Settings are small and infrequent; a route adds navigation state and a back path for little gain |
| Persist editor preferences on the server | There is no user account or server-side profile; browser-local is the honest scope |
| Free-form font sizes | A short fixed range keeps the editor readable and avoids a settings input that can break the layout |
| Persist font size as a CSS string | A numeric value is easier to validate and cannot inject arbitrary CSS |
| Add a “reset layout” button now | There is no persisted or resizable layout; the control would do nothing |
| Make the limits editable in the UI | The backend owns limits and reads them at startup; a UI field would imply enforcement it cannot provide |
| Recreate the editor when preferences change | A CodeMirror `Compartment` reconfigures the live instance without losing cursor or undo state |
| Skip the focus trap | A modal that lets Tab escape is a keyboard trap in reverse; the primitive should behave correctly for every dialog |
| Fit the graph on every activation | That would discard a user's pan and zoom whenever they switch tabs |
| Refit on every resize | The explicit fit control covers intentional refits; automatic refits fight the user's viewport |

## Consequences

- Theme and editor preferences survive a refresh; session query history still does not.
- Preferences are per browser and are not shared between tabs or machines.
- Server limits in the dialog can become stale if the environment changes them. The text says they are defaults and points at `docs/api.md`; the backend remains authoritative.
- The `?` shortcut does nothing while a dialog is open or while typing in a field.
- The dialog's focus management applies to all current and future uses of `Dialog`, including CSV import and query history.
- The graph now fits correctly on first view and on narrow screens, at the cost of a `ResizeObserver` and one extra render before the fit.
- Hiding metadata below `sm` removes the run identifier and operator count from the smallest layout; they remain available from `sm` upward and in the page title attributes.
- Phase H evidence is recorded in `docs/design/visual-qa.md`. QA scripts and screenshots were kept outside the repository; they are not a committed browser-test dependency.
