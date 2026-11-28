import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { QueryResults } from "./QueryResults";
import { ApiError } from "../../lib/api/client";
import type { QueryRunState } from "./useQueryRun";
import type { QueryColumn, QueryResult } from "../../types/query";

const columns: QueryColumn[] = [
  { id: "c1", name: "name", type: "text" },
  { id: "c2", name: "salary", type: "integer" },
];

function queryResult(overrides: Partial<QueryResult> = {}): QueryResult {
  return {
    queryRunId: "run-1",
    status: "completed",
    datasetId: "samples",
    columns,
    rows: [["Ada Lovelace", "145000"]],
    rowCount: 1,
    resultLimit: 1000,
    durationMs: 1.5,
    execution: {
      rootId: "n1",
      nodes: [],
      edges: [],
      durationMs: 1,
      status: "completed",
    },
    ...overrides,
  };
}

function runState(overrides: Partial<QueryRunState> = {}): QueryRunState {
  return {
    result: null,
    error: null,
    status: "idle",
    stale: false,
    run: () => undefined,
    cancel: () => undefined,
    ...overrides,
  };
}

afterEach(() => {
  Reflect.deleteProperty(navigator, "clipboard");
});

describe("QueryResults", () => {
  it("shows an idle empty state before a query runs", () => {
    render(<QueryResults state={runState()} />);

    expect(screen.getByText("No results yet")).toBeInTheDocument();
    expect(screen.getByText(/run the query to see its rows/i)).toBeInTheDocument();
  });

  it("shows an empty-result message without inventing rows", () => {
    render(
      <QueryResults
        state={runState({
          status: "completed",
          result: queryResult({ rows: [], rowCount: 0 }),
        })}
      />,
    );

    expect(screen.getByText("The query returned no rows.")).toBeInTheDocument();
    expect(screen.getByText("0 rows")).toBeInTheDocument();
  });

  it("keeps NULL and the empty string visually distinct", () => {
    render(
      <QueryResults
        state={runState({
          status: "completed",
          result: queryResult({
            columns: [
              { id: "c1", name: "missing", type: "text" },
              { id: "c2", name: "empty", type: "text" },
            ],
            rows: [[null, ""]],
            rowCount: 1,
          }),
        })}
      />,
    );

    expect(screen.getByText("NULL")).toBeInTheDocument();
    expect(screen.getByText('""')).toBeInTheDocument();
  });

  it("marks a preserved result as stale after a cancelled run", () => {
    render(
      <QueryResults
        state={runState({
          status: "cancelled",
          stale: true,
          result: queryResult(),
        })}
      />,
    );

    expect(screen.getByText("Query cancelled.")).toBeInTheDocument();
    expect(screen.getByText(/showing the last successful result/i)).toBeInTheDocument();
    expect(screen.getByText("Ada Lovelace")).toBeInTheDocument();
  });

  it("copies the result as CSV", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });

    render(
      <QueryResults
        state={runState({ status: "completed", result: queryResult() })}
        exportName="employees"
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /copy results as csv/i }));

    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith("name,salary\r\nAda Lovelace,145000\r\n"),
    );
    expect(await screen.findByText("Copied")).toBeInTheDocument();
  });

  it("adds a hint for an invalid grouping error", () => {
    render(
      <QueryResults
        state={runState({
          status: "failed",
          error: new ApiError(
            "Column name is neither grouped nor aggregated.",
            400,
            "invalid_grouping",
          ),
        })}
      />,
    );

    expect(
      screen.getByText(/every selected column must be grouped or aggregated/i),
    ).toBeInTheDocument();
  });
});
