import type { SQLNamespace } from "@codemirror/lang-sql";

export function tableSchema(tableName: string, columns: readonly { name: string }[]): SQLNamespace {
  return { [tableName]: columns.map((column) => column.name) };
}
