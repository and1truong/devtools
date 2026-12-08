// The left bar of the session list (spec 02 section 8.2). Its counts are totals:
// the other filters do not change them.

import type { ReactNode } from "react";
import {
  activeDays,
  ALL_WEEKS,
  type Filters,
  projectOptions,
  tagOptions,
  weekOptions,
} from "../../lib/sessionFilters.ts";
import { weekRange } from "../../lib/weeks.ts";
import type { Row } from "../../mygo.ts";
import { WeekPicker } from "./WeekPicker.tsx";

export function FilterBar({
  rows,
  now,
  filters,
  searching,
  registered,
  onFilter,
  onRenameProject,
  onDeleteProject,
  onRenameTag,
}: {
  rows: readonly Row[];
  now: number;
  filters: Filters;
  /** A search looks in every week; the week chosen holds again after it. */
  searching: boolean;
  /** The names of the registered projects. */
  registered: readonly string[];
  onFilter(change: Partial<Filters>): void;
  onRenameProject(name: string): void;
  onDeleteProject(name: string): void;
  onRenameTag(name: string): void;
}) {
  const total = rows.length;
  const tags = tagOptions(rows, filters.tag);
  return (
    <aside className="filter-bar" aria-label="Filters">
      <section>
        <h2>Weeks</h2>
        {searching && <p className="filter-hint">Searching all weeks</p>}
        <Choice
          label="All weeks"
          count={total}
          selected={filters.week === ALL_WEEKS}
          onClick={() => onFilter({ week: ALL_WEEKS })}
        />
        {weekOptions(rows, filters.week, now).map(({ key, week, count, picked }) => (
          <Choice
            key={key}
            label={
              <>
                Week {week.week}
                {picked && <span className="filter-picked">picked</span>}
              </>
            }
            sub={weekRange(week)}
            count={count}
            selected={filters.week === key}
            onClick={() => onFilter({ week: key })}
          />
        ))}
        <WeekPicker selected={filters.week} now={now} days={activeDays(rows)} onSelect={(week) => onFilter({ week })} />
      </section>

      <section>
        <h2>Show</h2>
        <Choice label="All" count={total} selected={!filters.named} onClick={() => onFilter({ named: false })} />
        <Choice
          label="Named"
          count={rows.filter((row) => row.name !== "").length}
          selected={filters.named}
          onClick={() => onFilter({ named: true })}
        />
      </section>

      <section>
        <h2>Projects</h2>
        <Choice label="All projects" count={total} selected={!filters.project} onClick={() => onFilter({ project: "" })} />
        {projectOptions(rows, registered, filters.project).map((project) => (
          <Choice
            key={project.name}
            label={project.name}
            count={project.count}
            selected={project.selected}
            onClick={() => onFilter({ project: project.selected ? "" : project.name })}
          >
            <IconButton label="Rename" icon="✎" onClick={() => onRenameProject(project.name)} />
            {project.registered ? (
              <IconButton label="Delete" icon="🗑" onClick={() => onDeleteProject(project.name)} />
            ) : (
              // Keeps the counts in one column.
              <span className="icon-space" />
            )}
          </Choice>
        ))}
      </section>

      {tags.length > 0 && (
        <section>
          <h2>Tags</h2>
          {tags.map((tag) => (
            <Choice
              key={tag.name}
              label={`#${tag.name}`}
              count={tag.count}
              selected={tag.selected}
              onClick={() => onFilter({ tag: tag.selected ? "" : tag.name })}
            >
              <IconButton label="Rename" icon="✎" onClick={() => onRenameTag(tag.name)} />
            </Choice>
          ))}
        </section>
      )}
    </aside>
  );
}

function Choice({
  label,
  sub,
  count,
  selected,
  onClick,
  children,
}: {
  label: ReactNode;
  sub?: string;
  count: number;
  selected: boolean;
  onClick(): void;
  /** The buttons next to the row. */
  children?: ReactNode;
}) {
  return (
    <div className={selected ? "filter-row selected" : "filter-row"}>
      <button type="button" className="filter-choice" aria-pressed={selected} onClick={onClick}>
        <span className="filter-label">
          <span>{label}</span>
          {sub && <span className="filter-sub">{sub}</span>}
        </span>
        <span className="filter-count">{count}</span>
      </button>
      {children}
    </div>
  );
}

function IconButton({ label, icon, onClick }: { label: string; icon: string; onClick(): void }) {
  return (
    <button type="button" className="icon-button" aria-label={label} title={label} onClick={onClick}>
      <span aria-hidden="true">{icon}</span>
    </button>
  );
}
