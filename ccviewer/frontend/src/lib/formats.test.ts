import { describe, expect, test } from "bun:test";
import {
  clockTime,
  compact,
  count,
  duration,
  money,
  relativeTime,
  shortDateTime,
  tildePath,
  wholeMoney,
} from "./formats.ts";

test("money", () => {
  expect(money(1.234)).toBe("$1.23");
  expect(money(0)).toBe("$0.00");
  expect(money(1234.5)).toBe("$1234.50");
  expect(money(0.5, true)).toBe("≥$0.50");
  expect(wholeMoney(1234)).toBe("$1,234");
  expect(wholeMoney(1234567.6)).toBe("$1,234,568");
});

test.each([
  [0, "0"],
  [999, "999"],
  [1000, "1.0k"],
  [1234, "1.2k"],
  [999_949, "999.9k"],
  [999_950, "1.00M"],
  [3_450_000, "3.45M"],
])("compact(%p) is %p", (n, text) => {
  expect(compact(n)).toBe(text);
});

test("plain numbers and times follow the locale", () => {
  expect(count(1234567, "en-US")).toBe("1,234,567");
  expect(count(1234567, "de-DE")).toBe("1.234.567");
  const at = new Date(2026, 2, 3, 14, 5, 9).getTime();
  expect(clockTime(at, "en-GB")).toBe("14:05:09");
});

test("short date and time", () => {
  expect(shortDateTime(new Date(2026, 2, 3, 14, 5).getTime())).toBe("Mar 3, 14:05");
  expect(shortDateTime(new Date(2026, 11, 31, 0, 0).getTime())).toBe("Dec 31, 00:00");
});

test.each([
  [-1000, "0s"],
  [0, "0s"],
  [400, "0s"],
  [42_000, "42s"],
  [59_600, "1m 0s"],
  [61_000, "1m 1s"],
  [3_599_000, "59m 59s"],
  [3_600_000, "1h 0m"],
  [7_380_000, "2h 3m"],
  [90_000_000, "25h 0m"],
])("duration(%p) is %p", (ms, text) => {
  expect(duration(ms)).toBe(text);
});

describe("relativeTime", () => {
  const now = new Date(2026, 5, 15, 12, 0, 0).getTime();
  const ago = (seconds: number) => relativeTime(now - seconds * 1000, now);

  test("counts up to a day", () => {
    expect(ago(-30)).toBe("just now");
    expect(ago(59)).toBe("just now");
    expect(ago(60)).toBe("1 min ago");
    expect(ago(3599)).toBe("59 min ago");
    expect(ago(3600)).toBe("1 h ago");
    expect(ago(86399)).toBe("23 h ago");
  });

  test("then by calendar day", () => {
    expect(ago(86400)).toBe("yesterday");
    expect(relativeTime(new Date(2026, 5, 14, 0, 1).getTime(), now)).toBe("yesterday");
    expect(relativeTime(new Date(2026, 5, 13, 11, 0).getTime(), now)).toBe("2 days ago");
    expect(relativeTime(new Date(2026, 5, 5, 23, 59).getTime(), now)).toBe("10 days ago");
  });
});

test("tildePath", () => {
  expect(tildePath("/Users/demo/work/garden")).toBe("~/work/garden");
  expect(tildePath("/Users/demo")).toBe("~");
  expect(tildePath("/Users/")).toBe("/Users/");
  expect(tildePath("/home/demo/work")).toBe("/home/demo/work");
  expect(tildePath("/srv/Users/demo")).toBe("/srv/Users/demo");
  expect(tildePath("")).toBe("");
});
