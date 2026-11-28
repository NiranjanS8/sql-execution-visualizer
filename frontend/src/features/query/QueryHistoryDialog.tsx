import { Play } from "lucide-react";

import { Badge } from "../../components/ui/Badge";
import { Button } from "../../components/ui/Button";
import { Dialog } from "../../components/ui/Dialog";
import { formatClockTime, formatDuration } from "../../lib/format";
import type { QueryHistoryEntry, QueryHistoryStatus } from "./useQueryHistory";

type QueryHistoryDialogProps = {
  open: boolean;
  entries: QueryHistoryEntry[];
  onClose: () => void;
  onLoad: (sql: string) => void;
  onRun: (sql: string) => void;
  onClear: () => void;
};

const statusTone: Record<QueryHistoryStatus, "success" | "danger" | "neutral"> = {
  completed: "success",
  failed: "danger",
  cancelled: "neutral",
};

export function QueryHistoryDialog({
  open,
  entries,
  onClose,
  onLoad,
  onRun,
  onClear,
}: QueryHistoryDialogProps) {
  return (
    <Dialog
      open={open}
      title="Query history"
      description="Runs from this session. Results are not stored."
      onClose={onClose}
      size="lg"
      footer={
        <>
          {entries.length > 0 ? <Button onClick={onClear}>Clear history</Button> : null}
          <Button onClick={onClose}>Close</Button>
        </>
      }
    >
      {entries.length === 0 ? (
        <div className="py-8 text-center">
          <p className="text-sm font-medium">No queries yet</p>
          <p className="mt-1 text-xs text-ink-faint">
            Run a query and it will appear here for the rest of this session.
          </p>
        </div>
      ) : (
        <ul className="space-y-2">
          {entries.map((entry) => (
            <li key={entry.id} className="rounded-md border border-line bg-elevated/40 px-3 py-2.5">
              <div className="flex flex-wrap items-center gap-2">
                <Badge tone={statusTone[entry.status]}>{entry.status}</Badge>
                <span className="text-[11px] text-ink-muted">{entry.tableName}</span>
                <span className="ml-auto font-mono text-[10px] text-ink-faint">
                  {formatClockTime(entry.ranAt)}
                </span>
              </div>

              <pre className="mt-2 max-h-28 overflow-auto whitespace-pre-wrap break-words font-mono text-[11px] leading-relaxed text-ink-muted">
                {entry.sql}
              </pre>

              <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[10px] text-ink-faint">
                {entry.rowCount !== null ? (
                  <span>
                    {entry.rowCount} {entry.rowCount === 1 ? "row" : "rows"}
                  </span>
                ) : null}
                {entry.durationMs !== null ? <span>{formatDuration(entry.durationMs)}</span> : null}
                {entry.errorCode ? <span className="text-danger">{entry.errorCode}</span> : null}
                {entry.errorMessage ? (
                  <span className="min-w-0 flex-1 basis-full truncate text-ink-muted">
                    {entry.errorMessage}
                  </span>
                ) : null}
              </div>

              <div className="mt-2 flex gap-2">
                <Button onClick={() => onLoad(entry.sql)}>Load</Button>
                <Button variant="primary" onClick={() => onRun(entry.sql)}>
                  <Play className="size-3.5" aria-hidden="true" />
                  Run
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
    </Dialog>
  );
}
