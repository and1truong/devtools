import { describe, expect, test } from "bun:test";
import { dayKey, isoWeek, monthGrid, monthTitle, parseWeekKey, shiftMonth, weekKey, weekRange, weekStart } from "./weeks.ts";

const day = (iso: string) => new Date(`${iso}T12:00:00Z`);

describe("isoWeek", () => {
  test.each([
    ["2026-01-01", "2026-W01"], // a Thursday
    ["2025-12-29", "2026-W01"], // its Monday, in the year before
    ["2025-12-28", "2025-W52"],
    ["2026-12-31", "2026-W53"],
    ["2027-01-03", "2026-W53"], // the Sunday, in the year after
    ["2027-01-04", "2027-W01"],
    ["2024-12-30", "2025-W01"],
    ["2021-01-01", "2020-W53"],
    ["2026-03-02", "2026-W10"], // Monday
    ["2026-03-08", "2026-W10"], // Sunday of the same week
    ["2026-03-09", "2026-W11"],
  ])("%s is in %s", (date, key) => {
    expect(weekKey(isoWeek(day(date)))).toBe(key);
  });

  test("goes by the UTC day", () => {
    expect(weekKey(isoWeek(new Date("2026-03-08T23:59:59.999Z")))).toBe("2026-W10");
    expect(weekKey(isoWeek(new Date("2026-03-09T00:00:00.000Z")))).toBe("2026-W11");
  });

  test("every Monday of ten years round trips", () => {
    for (let t = Date.UTC(2020, 0, 6); t < Date.UTC(2030, 0, 1); t += 7 * 24 * 60 * 60 * 1000) {
      const week = isoWeek(new Date(t));
      expect(weekStart(week).getTime()).toBe(t);
      expect(parseWeekKey(weekKey(week))).toEqual(week);
    }
  });
});

describe("parseWeekKey", () => {
  test("accepts existing weeks", () => {
    expect(parseWeekKey("2026-W53")).toEqual({ year: 2026, week: 53 });
    expect(parseWeekKey("2025-W01")).toEqual({ year: 2025, week: 1 });
  });

  test.each(["", "all", "2025-W53", "2026-W00", "2026-W54", "2026-W1", "2026-w01", "26-W01", " 2026-W01", "2026-W01x"])(
    "refuses %p",
    (key) => {
      expect(parseWeekKey(key)).toBeNull();
    },
  );
});

describe("weekRange", () => {
  test("names the Monday and the Sunday", () => {
    expect(weekRange({ year: 2025, week: 10 })).toBe("Mar 3–Mar 9");
    expect(weekRange({ year: 2026, week: 1 })).toBe("Dec 29–Jan 4");
  });
});

describe("dayKey", () => {
  test("names the UTC day", () => {
    expect(dayKey(new Date("2026-03-08T23:59:59.999Z"))).toBe("2026-03-08");
    expect(dayKey(new Date("2026-03-09T00:00:00.000Z"))).toBe("2026-03-09");
  });
});

describe("monthGrid", () => {
  const keys = (year: number, month: number) => monthGrid({ year, month }).map((row) => row.map(dayKey));

  test("is six weeks from the Monday on or before the 1st", () => {
    const march = keys(2026, 2); // March 1st 2026 is a Sunday
    expect(march).toHaveLength(6);
    expect(march.every((row) => row.length === 7)).toBe(true);
    expect(march[0]![0]).toBe("2026-02-23");
    expect(march[0]![6]).toBe("2026-03-01");
    expect(march[5]![6]).toBe("2026-04-05");
  });

  test("starts on the 1st when that is a Monday, and crosses years", () => {
    expect(keys(2026, 5)[0]![0]).toBe("2026-06-01");
    expect(keys(2027, 0)[0]![0]).toBe("2026-12-28");
    expect(keys(2026, 11).at(-1)![6]).toBe("2027-01-10");
  });

  test("every row is one ISO week", () => {
    for (const row of monthGrid({ year: 2026, month: 11 })) {
      expect(new Set(row.map((day) => weekKey(isoWeek(day)))).size).toBe(1);
    }
  });
});

describe("months", () => {
  test("shift over the ends of a year", () => {
    expect(shiftMonth({ year: 2026, month: 0 }, -1)).toEqual({ year: 2025, month: 11 });
    expect(shiftMonth({ year: 2026, month: 11 }, 1)).toEqual({ year: 2027, month: 0 });
  });

  test("are titled in en-US", () => {
    expect(monthTitle({ year: 2026, month: 2 })).toBe("March 2026");
    expect(monthTitle({ year: 2026, month: 0 })).toBe("January 2026");
  });
});
