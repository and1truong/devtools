// The calendar that picks a week (spec 02 section 8.3). Its days are local days,
// as the weeks of the list are.

import { type RefObject, useEffect, useRef, useState } from "react";
import { ALL_WEEKS, weekKeyAt } from "../../lib/sessionFilters.ts";
import { dayKey, type Month, monthGrid, monthTitle, parseWeekKey, shiftMonth, weekDay } from "../../lib/weeks.ts";
import { useOverlay } from "../context.ts";

interface CalendarProps {
  /** A week key, or ALL_WEEKS. */
  selected: string;
  now: number;
  /** The days with sessions, as dayKey writes them. */
  days: ReadonlySet<string>;
  onSelect(week: string): void;
}

export function WeekPicker(props: CalendarProps) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  return (
    <div className="week-picker" ref={root}>
      <button type="button" className="week-picker-button" aria-expanded={open} onClick={() => setOpen(!open)}>
        <span aria-hidden="true">📅</span> Pick a week…
      </button>
      {open && (
        <Calendar
          {...props}
          root={root}
          onClose={() => setOpen(false)}
          onSelect={(week) => {
            setOpen(false);
            props.onSelect(week);
          }}
        />
      )}
    </div>
  );
}

// The month of the Thursday, which a week over two months mostly lies in.
function monthShown(selected: string, now: number): Month {
  const week = selected === ALL_WEEKS ? null : parseWeekKey(selected);
  const day = week ? weekDay(week, 3) : new Date(now);
  return { year: day.getFullYear(), month: day.getMonth() };
}

function Calendar({
  selected,
  now,
  days,
  onSelect,
  onClose,
  root,
}: CalendarProps & { onClose(): void; root: RefObject<HTMLDivElement | null> }) {
  const [month, setMonth] = useState(() => monthShown(selected, now));
  const calendar = useRef<HTMLDivElement>(null);
  const today = dayKey(new Date(now));
  useOverlay(onClose);

  // A body, not an expression: an effect's return value is its cleanup.
  useEffect(() => {
    calendar.current?.scrollIntoView({ block: "nearest" });
  }, []);

  const close = useRef(onClose);
  close.current = onClose;
  useEffect(() => {
    const onPointerDown = (event: PointerEvent) => {
      if (!root.current?.contains(event.target as Node)) close.current();
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [root]);

  return (
    <div className="calendar" ref={calendar} role="dialog" aria-label="Pick a week">
      <div className="calendar-head">
        <button type="button" className="icon-button" aria-label="Previous month" onClick={() => setMonth(shiftMonth(month, -1))}>
          ‹
        </button>
        <strong>{monthTitle(month)}</strong>
        <button type="button" className="icon-button" aria-label="Next month" onClick={() => setMonth(shiftMonth(month, 1))}>
          ›
        </button>
      </div>
      <div className="calendar-row calendar-days" aria-hidden="true">
        {["Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"].map((day) => (
          <span key={day}>{day}</span>
        ))}
      </div>
      {monthGrid(month).map((row) => {
        const week = weekKeyAt(row[0]!.getTime());
        return (
          <div key={week} className={week === selected ? "calendar-row selected" : "calendar-row"}>
            {row.map((date) => {
              const day = dayKey(date);
              const classes = ["calendar-day"];
              if (date.getMonth() !== month.month) classes.push("outside");
              if (day === today) classes.push("today");
              return (
                <button
                  key={day}
                  type="button"
                  className={classes.join(" ")}
                  aria-label={days.has(day) ? `${day}, has sessions` : day}
                  aria-current={day === today ? "date" : undefined}
                  disabled={day > today}
                  onClick={() => onSelect(week)}
                >
                  {date.getDate()}
                  {days.has(day) && <span className="calendar-dot" />}
                </button>
              );
            })}
          </div>
        );
      })}
      <div className="calendar-foot">
        <span className="calendar-legend">
          <span className="calendar-dot" /> has sessions
        </span>
        <button type="button" className="button" onClick={() => onSelect(weekKeyAt(now))}>
          Today
        </button>
      </div>
    </div>
  );
}
