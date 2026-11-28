import { describe, expect, it } from "vitest";

import { csvFilename, resultToCsv } from "./csv";

describe("resultToCsv", () => {
  it("writes a header and rows with CRLF line endings", () => {
    const csv = resultToCsv([{ name: "name" }, { name: "salary" }], [["Ada Lovelace", "145000"]]);

    expect(csv).toBe("name,salary\r\nAda Lovelace,145000\r\n");
  });

  it("keeps NULL distinct from the empty string", () => {
    const csv = resultToCsv([{ name: "missing" }, { name: "empty" }], [[null, ""]]);

    expect(csv).toBe('missing,empty\r\n,""\r\n');
  });

  it("quotes fields containing separators, quotes, or line breaks", () => {
    const csv = resultToCsv([{ name: 'name, "quoted"' }], [['Ada, "The Countess"\nLovelace']]);

    expect(csv).toBe('"name, ""quoted"""\r\n"Ada, ""The Countess""\nLovelace"\r\n');
  });

  it("writes booleans as lowercase text", () => {
    const csv = resultToCsv([{ name: "active" }], [[true], [false]]);

    expect(csv).toBe("active\r\ntrue\r\nfalse\r\n");
  });
});

describe("csvFilename", () => {
  it("sanitizes the table name", () => {
    expect(csvFilename("employee salaries")).toBe("querylens-employee-salaries.csv");
    expect(csvFilename('"quoted"/name')).toBe("querylens-quoted-name.csv");
  });

  it("falls back when the name has no usable characters", () => {
    expect(csvFilename("...")).toBe("querylens-results.csv");
  });
});
