import { useCallback, useState } from "react";

export type QueryHistoryStatus = "completed" | "failed" | "cancelled";

export type QueryHistoryEntry = {
  id: string;
  datasetId: string;
  tableId: string;
  tableName: string;
  sql: string;
  status: QueryHistoryStatus;
  rowCount: number | null;
  durationMs: number | null;
  errorCode: string | null;
  errorMessage: string | null;
  ranAt: number;
};

export type QueryHistoryInput = Omit<QueryHistoryEntry, "id" | "ranAt">;

const DEFAULT_LIMIT = 50;

let sequence = 0;

export function useQueryHistory(limit = DEFAULT_LIMIT) {
  const [entries, setEntries] = useState<QueryHistoryEntry[]>([]);

  const record = useCallback(
    (input: QueryHistoryInput) => {
      const entry: QueryHistoryEntry = {
        ...input,
        id: `history-${++sequence}`,
        ranAt: Date.now(),
      };

      setEntries((current) => {
        const deduped = current.filter(
          (item) =>
            !(
              item.datasetId === input.datasetId &&
              item.tableId === input.tableId &&
              item.sql === input.sql
            ),
        );
        return [entry, ...deduped].slice(0, limit);
      });
    },
    [limit],
  );

  const clear = useCallback(() => setEntries([]), []);

  return { entries, record, clear };
}
