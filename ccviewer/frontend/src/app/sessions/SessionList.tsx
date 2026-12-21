// The session list (spec 02 sections 8 and 9). The filters are those of the
// address; the search text and what is open are kept in memory (spec 01 §7.9).

import { useEffect, useRef, useState } from "react";
import { isSearch } from "../../lib/fold.ts";
import { type SessionsQuery, sessionsPath } from "../../lib/router.ts";
import type { Source } from "../../lib/source.ts";
import {
  type Filters,
  filtersFromQuery,
  groupSessions,
  nameKey,
  openByDefault,
  projectOptions,
  projectRename,
  queryFromFilters,
  subtitle,
  visibleSessions,
  weekId,
  yearId,
} from "../../lib/sessionFilters.ts";
import { weekRange } from "../../lib/weeks.ts";
import { Projects, type Row, Sessions, Tags } from "../../mygo.ts";
import { errorText, useApp, useScreenKeys } from "../context.ts";
import { confirmDialog, promptDialog } from "../Dialogs.tsx";
import { askAllInsightsRunning } from "../insightRuns.ts";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";
import { FilterBar } from "./FilterBar.tsx";
import { type Rename, SessionRow } from "./SessionRow.tsx";

// What outlives the screen, until the page is reloaded.
const memory = {
  search: "",
  /** The years and weeks the user opened or closed under these filters. */
  toggled: { filters: "", open: {} as Record<string, boolean> },
  /** The registered projects last seen, by source; some have no session. */
  registered: {} as Partial<Record<Source, string[]>>,
};

export function SessionList({ source, query }: { source: Source; query: SessionsQuery }) {
  const { router, sessions, reloadSessions } = useApp();
  const { sessions: rows, now } = sessions;
  const filters = filtersFromQuery(query, now);

  const [search, setSearch] = useState(memory.search);
  const searchInput = useRef<HTMLInputElement>(null);
  useScreenKeys({ search: () => searchInput.current?.focus() });

  // A summary may have been started before this page was open, or have ended
  // without its event being heard.
  useEffect(() => askAllInsightsRunning(source, sessions.sessions), [source, sessions]);

  const [registered, setRegistered] = useState(() => memory.registered[source] ?? []);
  useEffect(() => {
    let stopped = false;
    setRegistered(memory.registered[source] ?? []);
    Projects.list(source).then(
      (projects) => {
        if (stopped) return;
        const names = projects.filter((p) => p.registered).map((p) => p.name);
        memory.registered[source] = names;
        setRegistered(names);
      },
      (error) => !stopped && showToast(`Error: ${errorText(error)}`),
    );
    return () => {
      stopped = true;
    };
  }, [source, sessions]);

  // Opened and closed groups hold until the filter changes.
  const signature = JSON.stringify(filters);
  const [toggled, setToggled] = useState(memory.toggled);
  if (toggled.filters !== signature) {
    memory.toggled = { filters: signature, open: {} };
    setToggled(memory.toggled);
  }

  const searching = isSearch(search);
  const shown = visibleSessions(rows, filters, search);
  const groups = groupSessions(shown);
  const defaults = openByDefault(groups, filters.week);
  // While searching, everything is open.
  const isOpen = (id: string) => searching || (toggled.open[id] ?? defaults.has(id));
  const toggle = (id: string) => {
    if (searching) return;
    memory.toggled = { filters: signature, open: { ...toggled.open, [id]: !isOpen(id) } };
    setToggled(memory.toggled);
  };

  // The filters of the address as it is now, for after a call.
  const currentFilters = (): Filters => {
    const { route } = router.location();
    return filtersFromQuery(route.page === "sessions" ? route.query : {}, now);
  };
  const setFilters = (change: Partial<Filters>) =>
    router.replace(sessionsPath(source, queryFromFilters({ ...currentFilters(), ...change }, now)));

  const reload = () => reloadSessions().catch((error) => showToast(`Error: ${errorText(error)}`));

  // ---- The rename and delete buttons of the filter bar (spec 02 section 8.4, G7) ----

  const renameProject = async (name: string) => {
    const onScreen = router.tokens.take();
    const names = projectOptions(rows, registered, "").map((p) => p.name);
    const input = await promptDialog({ message: `Rename project "${name}" to:`, defaultValue: name });
    if (input === null) return;
    const action = projectRename(name, input, names);
    if (action.kind === "none") return;
    let renamed: string;
    try {
      if (action.kind === "merge") {
        const merge = await confirmDialog({
          message: `Merge "${name}" into "${action.into}"?`,
          confirmLabel: "Merge",
          cancelIsDefault: true,
        });
        if (!merge) return;
        renamed = (await Projects.merge(source, name, action.into)).name;
      } else {
        renamed = (await Projects.rename(source, name, action.to)).name;
      }
    } catch (error) {
      showToast(`Rename failed: ${errorText(error)}`);
      return;
    }
    await reload();
    if (onScreen() && nameKey(currentFilters().project) === nameKey(name)) setFilters({ project: renamed });
  };

  const deleteProject = async (name: string) => {
    const ok = await confirmDialog({
      message: `Delete project "${name}"? Its sessions go back to automatic.`,
      confirmLabel: "Delete",
      cancelIsDefault: true,
    });
    if (!ok) return;
    try {
      await Projects.delete(source, name);
    } catch (error) {
      showToast(`Delete failed: ${errorText(error)}`);
      return;
    }
    // Gone at once, not only when the list of projects comes back.
    const names = (memory.registered[source] ?? []).filter((other) => nameKey(other) !== nameKey(name));
    memory.registered[source] = names;
    setRegistered(names);
    await reload();
  };

  const renameTag = async (name: string) => {
    const onScreen = router.tokens.take();
    const input = await promptDialog({ message: `Rename tag "${name}" to (an existing tag merges):`, defaultValue: name });
    const to = input?.trim();
    if (!to || to === name) return;
    let renamed: string;
    try {
      renamed = (await Tags.rename(source, name, to)).name;
    } catch (error) {
      showToast(`Rename failed: ${errorText(error)}`);
      return;
    }
    await reload();
    if (onScreen()) setFilters({ tag: renamed });
  };

  // ---- Renaming a session in place (spec 02 section 8.5) ----

  // Kept here, not in the row: a reload can move the row to another week.
  const [editing, setEditing] = useState<{ file: string; draft: string; saving: boolean } | null>(null);
  const stopEditing = (file: string) => setEditing((current) => (current?.file === file ? null : current));

  const save = async (row: Row) => {
    if (editing?.file !== row.file || editing.saving) return;
    const name = editing.draft.trim();
    if (name === row.name) return stopEditing(row.file);
    setEditing({ ...editing, saving: true });
    try {
      await Sessions.rename(source, row.id, name);
    } catch (error) {
      showToast(`Rename failed: ${errorText(error)}`);
      setEditing((current) => (current?.file === row.file ? { ...current, saving: false } : current));
      return;
    }
    await reload();
    stopEditing(row.file);
  };

  const rename = (row: Row): Rename => ({
    draft: editing?.file === row.file ? editing.draft : null,
    saving: editing?.file === row.file && editing.saving,
    start: () => setEditing({ file: row.file, draft: row.name, saving: false }),
    change: (draft) => setEditing({ file: row.file, draft, saving: false }),
    save: () => void save(row),
    cancel: () => stopEditing(row.file),
  });

  return (
    <>
      <TopBar
        crumbs={[{ label: source === "devin" ? "devin sessions" : "cc sessions" }]}
        source={source}
        subtitle={subtitle(rows, now)}
        actions={
          <label className="search">
            <span aria-hidden="true">🔍</span>
            <input
              ref={searchInput}
              type="text"
              placeholder="Search name, title, cwd, id…"
              aria-label="Search sessions"
              autoComplete="off"
              spellCheck={false}
              value={search}
              onChange={(e) => {
                memory.search = e.target.value;
                setSearch(e.target.value);
              }}
            />
            <kbd aria-hidden="true">/</kbd>
          </label>
        }
      />
      <div className="sessions">
        <FilterBar
          rows={rows}
          now={now}
          filters={filters}
          searching={searching}
          registered={registered}
          onFilter={setFilters}
          onRenameProject={(name) => void renameProject(name)}
          onDeleteProject={(name) => void deleteProject(name)}
          onRenameTag={(name) => void renameTag(name)}
        />
        <div className="content session-list">
          {/* With no session at all the list is empty, without a message. */}
          {rows.length > 0 && shown.length === 0 && <p className="muted">No sessions match.</p>}
          {groups.map(({ year, count, weeks }) => (
            <section key={year}>
              <h2 className="group-year">
                <button type="button" aria-expanded={isOpen(yearId(year))} onClick={() => toggle(yearId(year))}>
                  {year} <span className="group-count">{count}</span>
                </button>
              </h2>
              {isOpen(yearId(year)) &&
                weeks.map(({ key, week, rows: inWeek }) => (
                  <section key={key} className="group">
                    <h3 className="group-week">
                      <button type="button" aria-expanded={isOpen(weekId(key))} onClick={() => toggle(weekId(key))}>
                        Week {week.week} · {weekRange(week)} · {inWeek.length}
                      </button>
                    </h3>
                    {isOpen(weekId(key)) && inWeek.map((row) => <SessionRow key={row.file} row={row} rename={rename(row)} />)}
                  </section>
                ))}
            </section>
          ))}
        </div>
      </div>
    </>
  );
}
