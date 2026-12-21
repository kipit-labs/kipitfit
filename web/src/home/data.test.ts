import { describe, expect, it } from "vitest";

import { barG, estimates, plates, pushDay, records, setCount, setRecords, topSet, volumeG, workoutRecords } from "./data";

describe("the home page's example workout", () => {
  it("loads the bar to the top set's weight", () => {
    expect(barG + 2 * plates.reduce((a, b) => a + b)).toBe(topSet.weightG);
    expect(plates).toEqual([25000, 15000, 1250]);
  });
  it("breaks the records its history allows", () => {
    expect(setRecords.map((r) => [r.kind, r.value, r.previous])).toEqual([
      ["e1rm", 119583, 117000],
      ["weight", 102500, 100000],
    ]);
    // The whole workout beats no more than its first set, so the feed's count agrees with the hero.
    expect(workoutRecords.map((r) => r.kind)).toEqual(["e1rm", "weight"]);
    expect(records.e1rm).toBe(estimates[estimates.length - 1].valueG);
    expect(Math.max(...estimates.map((e) => e.valueG))).toBe(records.e1rm);
  });
  it("adds up", () => {
    expect(volumeG(pushDay)).toBe(3_890_000);
    expect(setCount(pushDay)).toBe(16);
  });
});
