import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { ExecutionNode, QueryColumn } from "../../types/query";
import { OperatorInspector } from "./OperatorInspector";

const columns: QueryColumn[] = [
  { id: "c1", name: "name", type: "text" },
  { id: "c2", name: "salary", type: "integer" },
];

function filterNode(overrides: Partial<ExecutionNode> = {}): ExecutionNode {
  return {
    id: "n2",
    kind: "filter",
    label: '"salary" > 50000',
    children: ["n3"],
    columns,
    rowsIn: 8,
    rowsOut: 3,
    durationMs: 2.4,
    status: "completed",
    input: {
      columns,
      rows: [
        ["Ada Lovelace", "145000"],
        ["Grace Hopper", "132000"],
        ["Alan Turing", "151000"],
      ],
      truncated: true,
    },
    output: {
      columns,
      rows: [["Ada Lovelace", "145000"]],
      truncated: false,
    },
    ...overrides,
  };
}

describe("OperatorInspector", () => {
  it("asks for a selection when nothing is selected", () => {
    render(<OperatorInspector node={null} />);

    expect(screen.getByText(/select an operator/i)).toBeInTheDocument();
  });

  it("shows backend metrics, configuration, schema, and samples", () => {
    render(<OperatorInspector node={filterNode()} />);

    expect(screen.getByRole("heading", { name: "Filter" })).toBeInTheDocument();
    expect(screen.getByText("OPERATOR · n2")).toBeInTheDocument();

    const metrics = screen.getByRole("region", { name: "Metrics" });
    expect(within(metrics).getByText("8")).toBeInTheDocument();
    expect(within(metrics).getByText("3")).toBeInTheDocument();
    expect(within(metrics).getByText("62.5%")).toBeInTheDocument();
    expect(within(metrics).getByText("2.4 ms")).toBeInTheDocument();

    expect(screen.getByText('"salary" > 50000')).toBeInTheDocument();

    const schema = screen.getByRole("region", { name: "Schema" });
    expect(within(schema).getAllByText("salary").length).toBeGreaterThan(0);
    expect(within(schema).getAllByText("integer").length).toBeGreaterThan(0);

    const inputSample = screen.getByRole("region", { name: "Input sample" });
    expect(within(inputSample).getByText("3 of 8 rows")).toBeInTheDocument();
    expect(within(inputSample).getByText("Ada Lovelace")).toBeInTheDocument();
    expect(within(inputSample).getByText(/sample truncated/i)).toBeInTheDocument();

    const outputSample = screen.getByRole("region", { name: "Output sample" });
    expect(within(outputSample).getByText("1 of 3 rows")).toBeInTheDocument();
    expect(within(outputSample).getByText("Ada Lovelace")).toBeInTheDocument();
  });

  it("does not claim an input for a scan", () => {
    const scan = filterNode({
      id: "n3",
      kind: "scan",
      label: "employees",
      rowsIn: 0,
      rowsOut: 3,
      input: { columns: [], rows: [], truncated: false },
    });

    render(<OperatorInspector node={scan} />);

    const metrics = screen.getByRole("region", { name: "Metrics" });
    expect(within(metrics).getByText("—")).toBeInTheDocument();

    const inputSample = screen.getByRole("region", { name: "Input sample" });
    expect(within(inputSample).getByText(/reads the table directly/i)).toBeInTheDocument();
  });

  it("shows an operator error from the backend", () => {
    render(
      <OperatorInspector node={filterNode({ status: "failed", error: "division by zero" })} />,
    );

    expect(screen.getByRole("alert")).toHaveTextContent("division by zero");
    expect(screen.getByText("failed")).toBeInTheDocument();
  });

  it("labels aggregate configuration as grouping", () => {
    const aggregate = filterNode({
      id: "n2",
      kind: "aggregate",
      label: "dept_id, COUNT(*)",
      rowsIn: 8,
      rowsOut: 3,
    });

    render(<OperatorInspector node={aggregate} />);

    expect(screen.getByRole("heading", { name: "Aggregate" })).toBeInTheDocument();
    expect(screen.getByText("grouping")).toBeInTheDocument();
    expect(screen.getByText("dept_id, COUNT(*)")).toBeInTheDocument();
  });

  it("shows both input streams for a join", () => {
    const leftColumns: QueryColumn[] = [
      { id: "c1", name: "name", type: "text" },
      { id: "c2", name: "dept_id", type: "integer" },
    ];
    const rightColumns: QueryColumn[] = [
      { id: "c1", name: "id", type: "integer" },
      { id: "c2", name: "name", type: "text" },
    ];
    const join = filterNode({
      id: "n2",
      kind: "join",
      label: "INNER JOIN ON (e.dept_id = d.id)",
      rowsIn: 12,
      rowsOut: 7,
      inputs: [
        {
          nodeId: "n3",
          rowsIn: 8,
          columns: leftColumns,
          rows: [["Ada Lovelace", "10"]],
          truncated: false,
        },
        {
          nodeId: "n4",
          rowsIn: 4,
          columns: rightColumns,
          rows: [["10", "Engineering"]],
          truncated: false,
        },
      ],
      input: {
        columns: leftColumns,
        rows: [["Ada Lovelace", "10"]],
        truncated: false,
      },
      output: {
        columns: [...leftColumns, ...rightColumns],
        rows: [["Ada Lovelace", "10", "10", "Engineering"]],
        truncated: false,
      },
    });

    render(<OperatorInspector node={join} />);

    expect(screen.getByRole("heading", { name: "Join" })).toBeInTheDocument();
    expect(screen.getByText("condition")).toBeInTheDocument();

    const schema = screen.getByRole("region", { name: "Schema" });
    expect(within(schema).getByText("in 1")).toBeInTheDocument();
    expect(within(schema).getByText("in 2")).toBeInTheDocument();
    expect(within(schema).getByText("out")).toBeInTheDocument();

    const left = screen.getByRole("region", { name: "Left input sample" });
    expect(within(left).getByText("1 of 8 rows")).toBeInTheDocument();
    expect(within(left).getByText("Ada Lovelace")).toBeInTheDocument();

    const right = screen.getByRole("region", { name: "Right input sample" });
    expect(within(right).getByText("1 of 4 rows")).toBeInTheDocument();
    expect(within(right).getByText("Engineering")).toBeInTheDocument();

    const output = screen.getByRole("region", { name: "Output sample" });
    expect(within(output).getByText("1 of 7 rows")).toBeInTheDocument();
  });
});
