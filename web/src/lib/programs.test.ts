import { describe, expect, it } from "vitest";

import type { Program } from "./api";
import { lastOf, nextDay } from "./programs";

const p = (weeks: number, days: [day: number, routineId: string][], last: Program["last"] = null): Program => ({
  id: "p",
  name: "P",
  weeks,
  days: days.map(([day, routineId]) => ({ day, routineId })),
  startedAt: "2026-01-01T00:00:00Z",
  last,
});
const spot = (week: number, day: number) => ({ week, day, doneAt: "2026-01-02T00:00:00Z" });

describe("a program's next day", () => {
  const ab = p(2, [[0, "a"], [1, "b"]]);

  it("goes through the week, then the weeks, then is done", () => {
    expect(nextDay(ab, null)).toEqual({ week: 0, day: 0, index: 0, routineId: "a" });
    expect(nextDay(ab, spot(0, 0))).toMatchObject({ week: 0, day: 1, routineId: "b" });
    expect(nextDay(ab, spot(0, 1))).toMatchObject({ week: 1, day: 0, routineId: "a" });
    expect(nextDay(ab, spot(1, 1))).toBe("done");
  });

  it("goes on when the program changed under it", () => {
    // The routine of day 1 was deleted.
    const holes = p(2, [[0, "a"], [2, "c"]]);
    expect(nextDay(holes, spot(0, 0))).toMatchObject({ day: 2, index: 1, routineId: "c" });
    expect(nextDay(holes, spot(0, 1))).toMatchObject({ week: 0, day: 2 });
    // Fewer days a week, fewer weeks, none left.
    expect(nextDay(ab, spot(0, 5))).toMatchObject({ week: 1, day: 0 });
    expect(nextDay(p(1, [[0, "a"]]), spot(3, 0))).toBe("done");
    expect(nextDay(p(2, []), null)).toBeNull();
  });

  it("counts the workouts not sent yet", () => {
    const waiting = [{ id: "p", ...spot(1, 0) }, { id: "p", ...spot(0, 1) }, { id: "other", ...spot(9, 9) }];
    expect(lastOf(ab, waiting)).toMatchObject({ week: 1, day: 0 });
    expect(lastOf(p(2, [[0, "a"]], spot(1, 1)), waiting)).toMatchObject({ week: 1, day: 1 });
    expect(lastOf(ab, [])).toBeNull();
  });
});
