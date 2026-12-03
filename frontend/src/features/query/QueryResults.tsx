import { useEffect, useState } from "react";
import { Ban, Check, CircleAlert, ClipboardCopy, Clock3, Download } from "lucide-react";

import { DataGrid } from "../../components/data/DataGrid";
import { Button } from "../../components/ui/Button";
import { cn } from "../../lib/cn";
import { csvFilename, downloadCsv, resultToCsv } from "../../lib/csv";
import { formatDuration } from "../../lib/format";
import { StaleNotice } from "./StaleNotice";
import type { QueryRunState } from "./useQueryRun";

const errorHints: Record<string, string> = {
  parse_error: "Check the SQL syntax near the reported position.",
  unsupported_syntax: "This construct is outside QueryLens's supported SQL subset.",
  unknown_table: "Check the table name and the selected dataset.",
  unknown_column: "Check the column name and its qualifier.",
  ambiguous_column: "Qualify the column with its table or alias.",
  duplicate_alias: "Give each source in the FROM clause a unique alias.",
  invalid_aggregate: "Aggregates cannot be nested or appear in WHERE, ON, or GROUP BY.",
  invalid_grouping: "Every selected column must be grouped or aggregated.",
  type_error: "Check operand types; QueryLens does not coerce implicitly.",
  execution_error: "The query failed while evaluating a row.",
  result_limit_exceeded: "Add a LIMIT or narrow the query; results are capped.",
  timeout: "The query exceeded the execution deadline.",
};

function ErrorNotice({ state }: { state: QueryRunState }) {
  const { error } = state;
  if (!error) {
    return null;
  }

  const hint = errorHints[error.code];

  return (
    <div
      role="alert"
      className="flex gap-2.5 rounded-md border border-danger/40 bg-danger/10 px-3 py-2.5"
    >
      <CircleAlert className="mt-0.5 size-4 shrink-0 text-danger" aria-hidden="true" />
      <div className="min-w-0">
        <div className="flex flex-wrap items-baseline gap-2">
          <span className="text-xs font-medium text-danger">Query failed</span>
          <span className="font-mono text-[10px] text-danger/80">{error.code}</span>
          {error.line ? (
            <span className="font-mono text-[10px] text-ink-faint">
              line {error.line}
              {error.column ? `, column ${error.column}` : ""}
            </span>
          ) : null}
        </div>
        <p className="mt-0.5 text-xs leading-relaxed text-ink-muted">{error.message}</p>
        {hint ? <p className="mt-1 text-[11px] leading-relaxed text-ink-faint">{hint}</p> : null}
      </div>
    </div>
  );
}

type QueryResultsProps = {
  state: QueryRunState;
  exportName?: string;
};

export function QueryResults({ state, exportName = "results" }: QueryResultsProps) {
  const { result, status, stale } = state;

  if (!result) {
    return (
      <div role="region" aria-label="Query results" className="flex h-full flex-col">
        <ResultsHeader state={state} exportName={exportName} />
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center px-6 py-10 text-center">
          {status === "running" ? (
            <>
              <Clock3 className="size-5 animate-pulse text-ink-faint" aria-hidden="true" />
              <p className="mt-2 text-xs text-ink-muted">Running query…</p>
            </>
          ) : (
            <>
              <p className="text-sm font-medium">No results yet</p>
              <p className="mt-1 max-w-xs text-xs leading-relaxed text-ink-faint">
                Run the query to see its rows, column types, and execution summary.
              </p>
            </>
          )}
          {status !== "running" ? (
            <div className="mt-4 w-full max-w-md">
              <ErrorNotice state={state} />
            </div>
          ) : null}
        </div>
      </div>
    );
  }

  return (
    <div role="region" aria-label="Query results" className="flex h-full min-h-0 flex-col">
      <ResultsHeader state={state} exportName={exportName} />

      <div className="min-h-0 flex-1 overflow-y-auto px-4 pb-4">
        {stale ? (
          <div className="mb-3">
            <StaleNotice />
          </div>
        ) : null}
        {state.error ? (
          <div className="mb-3">
            <ErrorNotice state={state} />
          </div>
        ) : null}
        {status === "cancelled" ? (
          <div className="mb-3 flex items-center gap-2 rounded-md border border-line bg-elevated px-3 py-2 text-xs text-ink-muted">
            <Ban className="size-3.5" aria-hidden="true" />
            Query cancelled.
          </div>
        ) : null}

        <div className="overflow-hidden rounded-lg border border-line bg-panel">
          <DataGrid
            columns={result.columns}
            rows={result.rows}
            emptyMessage="The query returned no rows."
            stickyHeader
          />
        </div>
      </div>
    </div>
  );
}

function ResultsHeader({ state, exportName }: { state: QueryRunState; exportName: string }) {
  const { result, status } = state;
  const [copyState, setCopyState] = useState<"idle" | "copied" | "error">("idle");

  useEffect(() => {
    if (copyState === "idle") {
      return;
    }
    const timer = window.setTimeout(() => setCopyState("idle"), 2000);
    return () => window.clearTimeout(timer);
  }, [copyState]);

  const handleCopy = async () => {
    if (!result) {
      return;
    }

    try {
      if (!navigator.clipboard) {
        throw new Error("Clipboard is unavailable.");
      }
      await navigator.clipboard.writeText(resultToCsv(result.columns, result.rows));
      setCopyState("copied");
    } catch {
      setCopyState("error");
    }
  };

  const handleDownload = () => {
    if (!result) {
      return;
    }
    downloadCsv(csvFilename(exportName), resultToCsv(result.columns, result.rows));
  };

  return (
    <div className="flex min-h-9 shrink-0 flex-wrap items-center gap-2 border-b border-line px-4 py-1">
      {status === "running" ? (
        <span className="flex items-center gap-1.5 text-[11px] text-ink-muted">
          <span className="size-1.5 animate-pulse rounded-full bg-accent" aria-hidden="true" />
          running
        </span>
      ) : null}

      {result ? (
        <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
          <div className="flex items-center gap-1">
            <Button
              size="sm"
              variant="ghost"
              onClick={() => void handleCopy()}
              aria-label="Copy results as CSV"
              title="Copy results as CSV"
            >
              {copyState === "copied" ? (
                <Check className="size-3.5" aria-hidden="true" />
              ) : (
                <ClipboardCopy className="size-3.5" aria-hidden="true" />
              )}
              <span aria-live="polite">
                {copyState === "copied"
                  ? "Copied"
                  : copyState === "error"
                    ? "Copy failed"
                    : "Copy CSV"}
              </span>
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={handleDownload}
              aria-label="Download results as CSV"
              title="Download results as CSV (NULL is an empty field; empty strings are quoted)"
            >
              <Download className="size-3.5" aria-hidden="true" />
              CSV
            </Button>
          </div>

          <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1 font-mono text-[10px] text-ink-faint">
            <span className={cn(status === "failed" && "text-warning")}>
              {result.rowCount} {result.rowCount === 1 ? "row" : "rows"}
            </span>
            <span>total {formatDuration(result.durationMs)}</span>
            <span>execution {formatDuration(result.execution.durationMs)}</span>
            <span>{result.execution.nodes.length} operators</span>
            <span>limit {result.resultLimit}</span>
            <span className="hidden max-w-[10rem] truncate sm:inline" title={result.queryRunId}>
              {result.queryRunId}
            </span>
          </div>
        </div>
      ) : null}
    </div>
  );
}
