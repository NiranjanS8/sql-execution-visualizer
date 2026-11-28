import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { useQueryHistory, type QueryHistoryInput } from "./useQueryHistory";

function input(overrides: Partial<QueryHistoryInput> = {}): QueryHistoryInput {
  return {
    datasetId: "samples",
    tableId: "employees",
    tableName: "employees",
    sql: "SELECT * FROM employees",
    status: "completed",
    rowCount: 8,
    durationMs: 1.2,
    errorCode: null,
    errorMessage: null,
    ...overrides,
  };
}

describe("useQueryHistory", () => {
  it("records newest first", () => {
    const { result } = renderHook(() => useQueryHistory());

    act(() => result.current.record(input({ sql: "SELECT 1" })));
    act(() => result.current.record(input({ sql: "SELECT 2" })));

    expect(result.current.entries.map((entry) => entry.sql)).toEqual(["SELECT 2", "SELECT 1"]);
  });

  it("deduplicates the same SQL for the same table and moves it to the front", () => {
    const { result } = renderHook(() => useQueryHistory());

    act(() => result.current.record(input({ sql: "SELECT 1" })));
    act(() => result.current.record(input({ sql: "SELECT 2" })));
    act(() => result.current.record(input({ sql: "SELECT 1", rowCount: 3 })));

    expect(result.current.entries).toHaveLength(2);
    expect(result.current.entries[0].sql).toBe("SELECT 1");
    expect(result.current.entries[0].rowCount).toBe(3);
  });

  it("keeps different tables separate", () => {
    const { result } = renderHook(() => useQueryHistory());

    act(() => result.current.record(input({ tableId: "employees", sql: "SELECT 1" })));
    act(() => result.current.record(input({ tableId: "departments", sql: "SELECT 1" })));

    expect(result.current.entries).toHaveLength(2);
  });

  it("caps the history at the configured limit", () => {
    const { result } = renderHook(() => useQueryHistory(2));

    act(() => result.current.record(input({ sql: "SELECT 1" })));
    act(() => result.current.record(input({ sql: "SELECT 2" })));
    act(() => result.current.record(input({ sql: "SELECT 3" })));

    expect(result.current.entries.map((entry) => entry.sql)).toEqual(["SELECT 3", "SELECT 2"]);
  });

  it("clears every entry", () => {
    const { result } = renderHook(() => useQueryHistory());

    act(() => result.current.record(input()));
    act(() => result.current.clear());

    expect(result.current.entries).toEqual([]);
  });
});
