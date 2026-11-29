import i18n from "i18next";
import { afterEach, beforeAll, describe, expect, it } from "vitest";

import { formatMeasure, measureUnit, parseMeasure } from "./measurements";

beforeAll(() => i18n.init({ lng: "en", resources: {} }));
afterEach(() => i18n.changeLanguage("en"));

describe("measurements", () => {
  it("shows each kind in its unit: lengths follow kg or lb", () => {
    expect(measureUnit("weight", "kg")).toBe("kg");
    expect(measureUnit("weight", "lb")).toBe("lb");
    expect(measureUnit("body_fat", "lb")).toBe("%");
    expect(measureUnit("waist", "kg")).toBe("cm");
    expect(measureUnit("waist", "lb")).toBe("in");
  });
  it("stores grams, tenths of a percent and millimetres", () => {
    expect(parseMeasure("weight", "80.5", "kg")).toBe(80500);
    expect(parseMeasure("weight", "180.2", "lb")).toBe(81737);
    expect(parseMeasure("body_fat", "18,5", "kg")).toBe(185);
    expect(parseMeasure("waist", "82.3", "kg")).toBe(823);
    expect(parseMeasure("waist", "32.5", "lb")).toBe(826);
    expect(parseMeasure("waist", " ", "kg")).toBeNull();
    expect(parseMeasure("waist", "x", "kg")).toBeUndefined();
  });
  it("shows a tenth", async () => {
    expect(formatMeasure("weight", 80500, "kg")).toBe("80.5");
    expect(formatMeasure("weight", 81737, "lb")).toBe("180.2");
    expect(formatMeasure("body_fat", 185, "kg")).toBe("18.5");
    expect(formatMeasure("waist", 826, "lb")).toBe("32.5");
    expect(formatMeasure("waist", 820, "kg")).toBe("82");
    await i18n.changeLanguage("fr");
    expect(formatMeasure("weight", 80500, "kg")).toBe("80,5");
  });
});
