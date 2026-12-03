# Visual QA — UI Phase H

**Date:** 2026-12-03
**Scope:** desktop, laptop, tablet, mobile, 200% zoom proxy, empty datasets, long identifiers, 1,000-row results, the query history and settings dialogs, light theme, keyboard-only navigation, and reduced motion.

## Method

The production bundle (`npm run build` → `vite preview`) was driven in headless Chrome with `playwright-core`. The QA harness, screenshots, and raw results were kept outside the repository in a temporary directory; they are not a committed dependency or a substitute for the Vitest suite.

Each viewport loaded the real API on `127.0.0.1:8787` with CORS for `http://localhost:4173`. The review selected the `employees` table, ran the default query, opened the execution plan and split view, opened history and settings, switched to the light theme, ran a join with `GROUP BY`/`HAVING`/`ORDER BY`, imported a 1,000-row CSV with long identifiers, and queried it.

Horizontal overflow was measured as `document.documentElement.scrollWidth > clientWidth` in each state, not by eye alone. Console errors, page errors, and console warnings were collected for the desktop core flow and the import/large-result flow.

## Viewports and results

| Viewport | Size | States checked | Result |
| --- | --- | --- | --- |
| Desktop | 1440 × 900 | initial, table, empty query, results, plan, split, history, settings, light settings, join/aggregate plan | Pass |
| Laptop | 1280 × 800 | initial, query, results, settings | Pass |
| Tablet | 834 × 1112 | initial, query, results, settings | Pass |
| Mobile | 390 × 844 | initial, query, results, settings | Pass |
| Zoom proxy | 720 × 450 | initial, query | Pass |

Every checked state reported no horizontal overflow. The final run reported zero console errors and zero console warnings in both the core flow and the import/large-result flow.

## Keyboard review

- Tab reaches the top-bar theme toggle and Settings button.
- Enter on Settings opens the dialog; focus is inside the dialog.
- Tabbing 25 times never moves focus outside the dialog.
- Escape closes the dialog and focus returns to the Settings button.
- From the table selection, Tab reaches the Query tab, then History, the example selector, Run, and the SQL editor. The editor is a real CodeMirror surface, not a textarea, and `Ctrl/Cmd + Enter` runs the query from it.
- In the SQL editor, `?` remains text; outside a text field, `?` opens settings.

One earlier probe stopped at the Run button and reported the editor as unreachable. A follow-up probe continued past Run and confirmed that Tab reaches `.cm-editor`'s content. The editor was already reachable; the first probe was incomplete. No code change was needed for focus order.

## Reduced motion and zoom

- With `prefers-reduced-motion: reduce`, the dialog panel's computed animation duration is `1e-05s`, so the entrance motion is effectively disabled.
- A 720 × 450 CSS viewport stands in for a 1440 × 900 window at 200% zoom. The shell, explorer, editor, and query output remained usable with no horizontal overflow. This is a layout proxy, not a real browser-zoom session; see the open checks below.

## Content stress

| Case | Result |
| --- | --- |
| No datasets | The explorer shows “No datasets yet” with the import action; no overflow |
| Long identifiers | A table with three long column names imports, previews, and renders without widening the page |
| 1,000-row result | Rows render in the bounded grid with the result-limit note; no overflow, no console errors |
| Join + aggregate plan | The 8-operator graph and the list view render the trace; the graph is fitted to the pane and remains pannable/zoomable |
| History and settings dialogs | Open, scroll, and close within the viewport at every tested size; the light theme re-renders the shared tokens correctly |

The join/aggregate graph appears at a small fit zoom because the eight-node plan is tall relative to the short plan pane. That is fit-to-view behaving as intended, not a missing render; the controls and minimap remain available.

## Fixes made during the review

- **Graph fit:** the plan pane stays mounted while hidden, so React Flow mounted at zero size and its initial fit did nothing. The canvas is now wrapped in `ReactFlowProvider`, observes its container, waits for initialized nodes and a non-zero size, and fits once. Initial visual evidence showed the graph at the top-left at an unusable zoom; after the fix it is centred and fitted.
- **Mobile overflow:** the run identifier and operator count widened the results header below `sm`. They are now hidden there (the run ID keeps its `title`), and the metadata remains visible from `sm` upward.
- **Mobile explorer and editor:** the explorer is capped at `38vh` and the editor row drops to 160px on small screens, so the results area is reachable without the page becoming one long scroll.
- **Favicon request:** the browser's automatic favicon request was the last console 404. An inline SVG favicon in `index.html` removed it.
- **Dialog accessibility:** focus trap, focus restore, unique title IDs, and reduced-motion-aware entrance motion were added while the dialog was being reused for settings.
- **Console noise:** the final run has no console errors or warnings in either flow.

## Design-spec comparison

The implemented interface matches the Instrumented Workbench direction: dark-first neutral surfaces, a quiet shell around the graph and data, compact operator cards with family accents, monospace technical metadata, and borders rather than decorative shadows. Light mode uses the designed light tokens rather than a filter or inversion.

Two differences between the original design plan and the build are intentional and now documented in the design system:

- The explorer is a fixed 260px column at `lg` and stacks above the workbench below it. Resizable panels remain deferred with UI Phase B; there is no drag handle or persisted layout.
- The plan pane, not a drawer, is the compact fallback. On small screens the explorer stacks, the output tabs remain, and the list view is one tap away.

The plan pane is short on laptops, so a tall plan fits at a small zoom. That is fit-to-view, not a rendering failure; the zoom controls, Fit view, and list view are all available.

## Open checks / needs verification

- A real 200% browser zoom session (CSS `zoom`, browser zoom controls, or OS scaling) has not been run; the 720 × 450 viewport is a layout proxy only.
- Screen-reader output has not been verified with NVDA, JAWS, or VoiceOver. Focus order and labels were checked in the accessibility tree through role/name queries.
- Touch interaction on a physical tablet or phone has not been tested; the viewport checks used a desktop browser engine.
- Firefox, Safari, and OS high-contrast mode have not been checked.
- Plans much larger than eight operators, and long unbroken identifiers inside error messages, remain worth a follow-up stress pass.
- Mobile landscape and very short viewports were not part of this pass.
