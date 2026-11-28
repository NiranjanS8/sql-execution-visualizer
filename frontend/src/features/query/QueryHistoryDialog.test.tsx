import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { QueryHistoryDialog } from "./QueryHistoryDialog";
import type { QueryHistoryEntry } from "./useQueryHistory";

function entry(overrides: Partial<QueryHistoryEntry> = {}): QueryHistoryEntry {
  return {
    id: "history-1",
    datasetId: "samples",
    tableId: "employees",
    tableName: "employees",
    sql: "SELECT * FROM employees",
    status: "completed",
    rowCount: 8,
    durationMs: 1.2,
    errorCode: null,
    errorMessage: null,
    ranAt: Date.parse("2026-11-28T10:15:00Z"),
    ...overrides,
  };
}

describe("QueryHistoryDialog", () => {
  it("shows an empty state when nothing has run", () => {
    render(
      <QueryHistoryDialog
        open
        entries={[]}
        onClose={() => undefined}
        onLoad={() => undefined}
        onRun={() => undefined}
        onClear={() => undefined}
      />,
    );

    expect(screen.getByText("No queries yet")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Close" })).toBeInTheDocument();
  });

  it("loads and reruns a stored query", () => {
    const onLoad = vi.fn();
    const onRun = vi.fn();

    render(
      <QueryHistoryDialog
        open
        entries={[entry()]}
        onClose={() => undefined}
        onLoad={onLoad}
        onRun={onRun}
        onClear={() => undefined}
      />,
    );

    expect(screen.getByText("SELECT * FROM employees")).toBeInTheDocument();
    expect(screen.getByText("8 rows")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Load" }));
    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    expect(onLoad).toHaveBeenCalledWith("SELECT * FROM employees");
    expect(onRun).toHaveBeenCalledWith("SELECT * FROM employees");
  });

  it("shows failed runs with their error code", () => {
    render(
      <QueryHistoryDialog
        open
        entries={[
          entry({
            status: "failed",
            rowCount: null,
            durationMs: null,
            errorCode: "invalid_grouping",
            errorMessage: "Column name is neither grouped nor aggregated.",
          }),
        ]}
        onClose={() => undefined}
        onLoad={() => undefined}
        onRun={() => undefined}
        onClear={() => undefined}
      />,
    );

    expect(screen.getByText("failed")).toBeInTheDocument();
    expect(screen.getByText("invalid_grouping")).toBeInTheDocument();
  });

  it("clears the history", () => {
    const onClear = vi.fn();

    render(
      <QueryHistoryDialog
        open
        entries={[entry()]}
        onClose={() => undefined}
        onLoad={() => undefined}
        onRun={() => undefined}
        onClear={onClear}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Clear history" }));

    expect(onClear).toHaveBeenCalledOnce();
  });
});
