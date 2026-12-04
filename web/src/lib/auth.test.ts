import { describe, expect, it } from "vitest";

import { movedLink } from "./auth";

describe("movedLink", () => {
  it("moves the token of the links emailed before into the hash", () => {
    expect(movedLink("/reset", "?token=a-b_c")).toBe("/reset-password#token=a-b_c");
    expect(movedLink("/invite", "?token=x")).toBe("/invite#token=x");
  });
  it("leaves any other address", () => {
    expect(movedLink("/invite", "")).toBeNull();
    expect(movedLink("/reset-password", "?token=x")).toBeNull();
    expect(movedLink("/history", "?token=x")).toBeNull();
  });
});
