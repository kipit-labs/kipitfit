import { describe, expect, it } from "vitest";

import { nextSort, sortBy } from "./sort";

describe("sortBy", () => {
  const rows = [
    { name: "b", n: 2 },
    { name: "a", n: 3 },
    { name: "c", n: 2 },
  ];
  it("sorts by numbers either way, keeping ties in their order", () => {
    expect(sortBy(rows, (r) => r.n, "asc").map((r) => r.name)).toEqual(["b", "c", "a"]);
    expect(sortBy(rows, (r) => r.n, "desc").map((r) => r.name)).toEqual(["a", "b", "c"]);
  });
  it("sorts text", () => {
    expect(sortBy(rows, (r) => r.name, "asc").map((r) => r.name)).toEqual(["a", "b", "c"]);
  });
  it("turns the same column around, starts another with its first direction", () => {
    expect(nextSort({ key: "date", dir: "desc" }, "date", "desc")).toEqual({ key: "date", dir: "asc" });
    expect(nextSort({ key: "date", dir: "desc" }, "title", "asc")).toEqual({ key: "title", dir: "asc" });
  });
});
