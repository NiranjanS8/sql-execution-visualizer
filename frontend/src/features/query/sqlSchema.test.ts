import { describe, expect, it } from "vitest";

import { tableSchema } from "./sqlSchema";

describe("tableSchema", () => {
  it("maps a table name to its column names", () => {
    expect(tableSchema("employees", [{ name: "id" }, { name: "name" }])).toEqual({
      employees: ["id", "name"],
    });
  });

  it("keeps an empty table addressable", () => {
    expect(tableSchema("empty", [])).toEqual({ empty: [] });
  });
});
