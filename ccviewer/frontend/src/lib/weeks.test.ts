import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { dayKey, isoWeek, monthGrid, monthTitle, parseWeekKey, shiftMonth, weekDay, weekKey, weekRange, weekStart } from "./weeks.ts";

// The tests hold in any time zone. The test command of S10 runs them in zones
// with daylight saving, east and west of Greenwich (docs/plan/07-tests.md).

// A time without a zone is local time.
const day = (iso: string) => new Date(`${iso}T12:00:00`);
const local = (iso: string) => new Date(iso);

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

  test("goes by the local day", () => {
    expect(weekKey(isoWeek(local("2026-03-08T23:59:59.999")))).toBe("2026-W10");
    expect(weekKey(isoWeek(local("2026-03-09T00:00:00.000")))).toBe("2026-W11");
  });

  test("every week of ten years round trips, from its first moment to its last", () => {
    for (let monday = new Date(2020, 0, 6); monday.getFullYear() < 2030; monday.setDate(monday.getDate() + 7)) {
      const week = isoWeek(monday);
      expect(weekStart(week).getTime()).toBe(monday.getTime());
      expect(parseWeekKey(weekKey(week))).toEqual(week);
      const sunday = weekDay(week, 6);
      sunday.setHours(23, 59, 59, 999);
      expect(weekKey(isoWeek(sunday))).toBe(weekKey(week));
      expect(weekKey(isoWeek(new Date(sunday.getTime() + 1)))).not.toBe(weekKey(week));
    }
  });

  // The Sundays the clocks change on, in Sydney and in New York.
  test.each([
    ["2026-04-05", "2026-W14"],
    ["2026-10-04", "2026-W40"],
    ["2026-03-08", "2026-W10"],
    ["2026-11-01", "2026-W44"],
  ])("the week ending on %s ends at its midnight", (sunday, key) => {
    for (const time of ["00:00", "01:30", "02:30", "03:30", "23:59"]) {
      expect(weekKey(isoWeek(local(`${sunday}T${time}`)))).toBe(key);
    }
    const next = parseWeekKey(key)!;
    expect(weekKey(isoWeek(new Date(weekStart({ ...next, week: next.week + 1 }).getTime() - 1)))).toBe(key);
    expect(dayKey(weekDay(next, 6))).toBe(sunday);
  });
});

describe("east of Greenwich", () => {
  const zone = process.env.TZ;
  beforeAll(() => {
    process.env.TZ = "Australia/Brisbane"; // UTC+10, all year
  });
  afterAll(() => {
    process.env.TZ = zone ?? "Etc/UTC";
  });

  test("a session of Monday 08:00 belongs to the week of that Monday", () => {
    const monday = new Date("2026-06-07T22:00:00Z"); // Sunday still, in UTC
    expect([monday.getDay(), monday.getHours()]).toEqual([1, 8]);
    expect(weekKey(isoWeek(monday))).toBe("2026-W24");
    expect(weekRange(isoWeek(monday))).toBe("Jun 8–Jun 14");
    expect(dayKey(monday)).toBe("2026-06-08");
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
  test("names the local day", () => {
    expect(dayKey(local("2026-03-08T23:59:59.999"))).toBe("2026-03-08");
    expect(dayKey(local("2026-03-09T00:00:00.000"))).toBe("2026-03-09");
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

  test("every row is one ISO week of seven days in turn", () => {
    for (let month = 0; month < 12; month++) {
      const days = monthGrid({ year: 2026, month }).flat();
      expect(new Set(days.map(dayKey)).size).toBe(42);
      for (let row = 0; row < 6; row++) {
        const week = days.slice(row * 7, row * 7 + 7);
        expect(week.map((day) => day.getDay())).toEqual([1, 2, 3, 4, 5, 6, 0]);
        expect(new Set(week.map((day) => weekKey(isoWeek(day)))).size).toBe(1);
      }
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
