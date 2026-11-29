import i18n from "i18next";
import { beforeAll, describe, expect, it } from "vitest";

import { perSide, ramp, repMaxes, standardPlates } from "./plates";

beforeAll(() => i18n.init({ lng: "en", resources: {} }));
const kg = standardPlates.kg,
  lb = standardPlates.lb;

describe("plates", () => {
  it("loads each side heaviest first, and says what's left over", () => {
    expect(perSide(100000, kg)).toEqual({ plates: [25000, 15000], leftG: 0 });
    expect(perSide(142500, kg)).toEqual({ plates: [25000, 25000, 10000, 1250], leftG: 0 });
    expect(perSide(101000, kg)).toEqual({ plates: [25000, 15000], leftG: 1000 });
    expect(perSide(20000, kg)).toEqual({ plates: [], leftG: 0 });
    expect(perSide(15000, kg)).toBeUndefined();
  });
  it("loads lb sets despite gram rounding", () => {
    // 225 lb: a 45 lb plate a side, though 225 lb in grams is a gram short of bar + 2 plates.
    expect(perSide(102058, lb)).toEqual({ plates: [20412, 20412], leftG: 0 });
  });
  it("ramps up to a working weight in loadable steps", () => {
    expect(ramp(130000, kg)).toEqual([
      { weightG: 20000, reps: 10 },
      { weightG: 60000, reps: 5 },
      { weightG: 90000, reps: 3 },
      { weightG: 115000, reps: 2 },
    ]);
    expect(ramp(102058, lb).map((s) => s.weightG)).toEqual([20412, 45360, 72576, 90720]);
    // Close to the bar, the steps that would repeat a weight drop out.
    expect(ramp(30000, kg)).toEqual([{ weightG: 20000, reps: 10 }, { weightG: 25000, reps: 2 }]);
    expect(ramp(20000, kg)).toEqual([]);
  });
  it("estimates what you lift for 1 to 10 reps", () => {
    const t = repMaxes(100000, 5);
    expect(t?.[0]).toEqual({ reps: 1, weightG: 116667 });
    expect(t?.[4]).toEqual({ reps: 5, weightG: 100000 });
    expect(t).toHaveLength(10);
    expect(repMaxes(100000, 15)).toBeUndefined();
  });
});
