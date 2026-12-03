import { useEffect, useMemo, useRef, useState } from "react";
import { Columns2, History, Play, Square } from "lucide-react";

import { Badge } from "../../components/ui/Badge";
import { Button } from "../../components/ui/Button";
import { TabButton } from "../../components/ui/TabButton";
import { cn } from "../../lib/cn";
import type { Column } from "../../types/dataset";
import { ExecutionPlanView } from "../execution-plan/ExecutionPlanView";
import { useTable } from "../datasets/useDatasets";
import { QueryHistoryDialog } from "./QueryHistoryDialog";
import { QueryResults } from "./QueryResults";
import { SqlEditor } from "./SqlEditor";
import { useQueryRun } from "./useQueryRun";
import type { QueryHistoryEntry, QueryHistoryInput } from "./useQueryHistory";

type QueryWorkbenchProps = {
  datasetId: string;
  datasetName: string;
  tableId: string;
  tableName: string;
  history: QueryHistoryEntry[];
  onRecordHistory: (entry: QueryHistoryInput) => void;
  onClearHistory: () => void;
  visible?: boolean;
};

type Example = {
  label: string;
  sql: string;
};

type OutputTab = "results" | "plan" | "split";

// Generated examples must be valid for every imported table, including names
// that collide with reserved words, so identifiers are always quoted.
function quoteIdentifier(name: string): string {
  return `"${name.replaceAll('"', '""')}"`;
}

function defaultSQL(tableName: string): string {
  return `SELECT * FROM ${quoteIdentifier(tableName)} LIMIT 100;`;
}

function examplesFor(tableName: string, columns: Column[]): Example[] {
  const table = quoteIdentifier(tableName);
  const examples: Example[] = [{ label: "Preview rows", sql: defaultSQL(tableName) }];

  const sortable = columns.find((column) => column.type !== "boolean");
  if (sortable) {
    const name = quoteIdentifier(sortable.name);
    examples.push({
      label: `Order by ${sortable.name}`,
      sql: `SELECT * FROM ${table} ORDER BY ${name} LIMIT 100;`,
    });
  }

  const numeric = columns.find((column) => column.type === "integer" || column.type === "decimal");
  if (numeric) {
    const name = quoteIdentifier(numeric.name);
    examples.push({
      label: `Filter on ${numeric.name}`,
      sql: `SELECT * FROM ${table} WHERE ${name} > 0 LIMIT 100;`,
    });
  }

  const text = columns.find((column) => column.type === "text");
  if (text) {
    const name = quoteIdentifier(text.name);
    examples.push({
      label: `Select ${text.name}`,
      sql: `SELECT ${name} FROM ${table} LIMIT 100;`,
    });
  }

  return examples;
}

export function QueryWorkbench({
  datasetId,
  datasetName,
  tableId,
  tableName,
  history,
  onRecordHistory,
  onClearHistory,
  visible = true,
}: QueryWorkbenchProps) {
  const table = useTable(datasetId, tableId);
  const [sql, setSql] = useState(() => defaultSQL(tableName));
  const [example, setExample] = useState("");
  const [outputTab, setOutputTab] = useState<OutputTab>("results");
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null);
  const [historyOpen, setHistoryOpen] = useState(false);
  const pendingRun = useRef<string | null>(null);
  const query = useQueryRun(datasetId);
  const {
    cancel: cancelQuery,
    error: queryError,
    result: queryResult,
    status: queryStatus,
  } = query;

  const runId = queryResult?.queryRunId ?? null;
  const columns = useMemo(() => table.data?.columns ?? [], [table.data?.columns]);

  const examples = useMemo(() => examplesFor(tableName, columns), [tableName, columns]);

  const canRun = queryStatus !== "running" && sql.trim() !== "";

  const handleRun = (sqlToRun: string) => {
    if (queryStatus === "running" || sqlToRun.trim() === "") {
      return;
    }
    setSql(sqlToRun);
    setSelectedNodeId(null);
    pendingRun.current = sqlToRun;
    query.run(sqlToRun);
  };

  const handleRunCurrent = () => handleRun(sql);

  useEffect(() => {
    if (queryStatus !== "running") {
      return;
    }

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        cancelQuery();
      }
    };

    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [cancelQuery, queryStatus]);

  useEffect(() => {
    const pending = pendingRun.current;
    if (!pending) {
      return;
    }

    if (queryStatus === "completed" && queryResult) {
      onRecordHistory({
        datasetId,
        tableId,
        tableName,
        sql: pending,
        status: "completed",
        rowCount: queryResult.rowCount,
        durationMs: queryResult.durationMs,
        errorCode: null,
        errorMessage: null,
      });
      pendingRun.current = null;
      return;
    }

    if (queryStatus === "failed" && queryError) {
      onRecordHistory({
        datasetId,
        tableId,
        tableName,
        sql: pending,
        status: "failed",
        rowCount: null,
        durationMs: null,
        errorCode: queryError.code,
        errorMessage: queryError.message,
      });
      pendingRun.current = null;
      return;
    }

    if (queryStatus === "cancelled") {
      onRecordHistory({
        datasetId,
        tableId,
        tableName,
        sql: pending,
        status: "cancelled",
        rowCount: null,
        durationMs: null,
        errorCode: null,
        errorMessage: null,
      });
      pendingRun.current = null;
    }
  }, [datasetId, tableId, tableName, onRecordHistory, queryError, queryResult, queryStatus]);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex min-h-11 shrink-0 flex-wrap items-center gap-2 border-b border-line px-4 py-1.5">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-sm font-semibold tracking-tight">Query</h2>
            <Badge tone="neutral">{datasetName}</Badge>
            <Badge tone="neutral">{tableName}</Badge>
          </div>
          <p className="text-[10px] text-ink-faint">
            Ctrl/Cmd + Enter to run · Ctrl+Space for suggestions · Esc to cancel
          </p>
        </div>

        <div className="ml-auto flex flex-wrap items-center gap-2">
          <Button
            onClick={() => setHistoryOpen(true)}
            aria-label="Query history"
            title="Query history"
          >
            <History className="size-3.5" aria-hidden="true" />
            History
            {history.length > 0 ? (
              <span className="rounded-full bg-elevated px-1.5 font-mono text-[10px] text-ink-faint">
                {history.length}
              </span>
            ) : null}
          </Button>

          <label className="sr-only" htmlFor="query-example">
            Example queries
          </label>
          <select
            id="query-example"
            value={example}
            onChange={(event) => {
              const next = event.target.value;
              setExample(next);
              if (next) {
                setSql(next);
              }
            }}
            className="h-7 max-w-44 rounded-sm border border-line bg-panel px-2 text-xs text-ink-muted"
          >
            <option value="">Examples…</option>
            {examples.map((item) => (
              <option key={item.label} value={item.sql}>
                {item.label}
              </option>
            ))}
          </select>

          <Button variant="primary" onClick={handleRunCurrent} disabled={!canRun}>
            <Play className="size-3.5" aria-hidden="true" />
            Run
          </Button>

          {queryStatus === "running" ? (
            <Button onClick={cancelQuery}>
              <Square className="size-3.5" aria-hidden="true" />
              Cancel
            </Button>
          ) : null}
        </div>
      </div>

      <div className="grid min-h-0 flex-1 grid-rows-[minmax(100px,160px)_minmax(0,1fr)] sm:grid-rows-[minmax(120px,220px)_minmax(0,1fr)]">
        <section aria-label="SQL editor" className="min-h-0 border-b border-line bg-panel">
          <SqlEditor
            value={sql}
            onChange={setSql}
            onRun={handleRunCurrent}
            tableName={tableName}
            columns={columns}
            visible={visible}
          />
        </section>

        <div className="flex min-h-0 flex-col">
          <div
            role="tablist"
            aria-label="Query output"
            className="flex h-9 shrink-0 items-center gap-1 border-b border-line px-4"
          >
            <TabButton active={outputTab === "results"} onClick={() => setOutputTab("results")}>
              Results
            </TabButton>
            <TabButton active={outputTab === "plan"} onClick={() => setOutputTab("plan")}>
              Execution plan
            </TabButton>
            <TabButton active={outputTab === "split"} onClick={() => setOutputTab("split")}>
              <Columns2 className="mr-1 inline size-3.5" aria-hidden="true" />
              Split
            </TabButton>
            {queryResult ? (
              <span className="ml-auto hidden font-mono text-[10px] text-ink-faint sm:inline">
                {queryResult.execution.nodes.length} operators
              </span>
            ) : null}
          </div>

          <div
            className={cn("min-h-0 flex-1", outputTab === "split" && "flex flex-col lg:flex-row")}
          >
            <div
              className={cn(
                "min-h-0",
                outputTab === "split"
                  ? "flex-1 border-b border-line lg:border-r lg:border-b-0"
                  : "h-full",
                outputTab !== "results" && outputTab !== "split" && "hidden",
              )}
            >
              <QueryResults state={query} exportName={tableName} />
            </div>
            <div
              className={cn(
                "min-h-0",
                outputTab === "split" ? "flex-1" : "h-full",
                outputTab !== "plan" && outputTab !== "split" && "hidden",
              )}
            >
              <ExecutionPlanView
                key={runId ?? "no-run"}
                state={query}
                selectedNodeId={selectedNodeId}
                onSelectNode={setSelectedNodeId}
                active={visible && (outputTab === "plan" || outputTab === "split")}
              />
            </div>
          </div>
        </div>
      </div>

      <QueryHistoryDialog
        open={historyOpen}
        entries={history}
        onClose={() => setHistoryOpen(false)}
        onLoad={(next) => {
          setSql(next);
          setHistoryOpen(false);
        }}
        onRun={(next) => {
          setHistoryOpen(false);
          handleRun(next);
        }}
        onClear={onClearHistory}
      />
    </div>
  );
}
