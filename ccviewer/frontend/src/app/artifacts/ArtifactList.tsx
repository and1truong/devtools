// The list of artifacts (spec 09 lines 59 to 63). The search and the selected
// tags are those of the address; sort and layout are kept in localStorage.

import { onFileDrop } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import {
  filterArtifacts,
  isFiltered,
  resultLine,
  selectedTags,
  SORTS,
  sortArtifacts,
  tagChoices,
  toggleTag,
} from "../../lib/artifactFilters.ts";
import { tagKey } from "../../lib/fold.ts";
import { artifactNewPath, artifactsPath, artifactTrashPath } from "../../lib/router.ts";
import { type ArtifactLayout, type ArtifactSort, prefs } from "../../lib/storage.ts";
import { type Artifact, type ArtifactList as Listed, Artifacts } from "../../mygo.ts";
import { useApp, useScreenKeys } from "../context.ts";
import { TopBar } from "../TopBar.tsx";
import { ArtifactCard } from "./ArtifactCard.tsx";
import { keepDrop, useArtifactData, useThumbnailURLs } from "./data.ts";
import { EditDrawer } from "./EditDrawer.tsx";
import { TagRow } from "./TagRow.tsx";

export function ArtifactList({ q, tags }: { q: string; tags: string[] }) {
  const { data, error } = useArtifactData(Artifacts.list);
  if (!data) {
    return (
      <>
        <TopBar crumbs={[{ label: "Artifacts" }]} />
        {error ? (
          <p className="content error" role="alert">
            Error: {error}
          </p>
        ) : (
          <p className="content muted">Loading…</p>
        )}
      </>
    );
  }
  return data.artifacts.length === 0 ? <Empty trashCount={data.trashCount} /> : <Filled data={data} q={q} tags={tags} />;
}

function TrashLink({ count }: { count: number }) {
  return (
    <a className="button" href={artifactTrashPath()}>
      Trash <span className="art-chip-count">{count}</span>
    </a>
  );
}

// With no artifact at all. A file dropped here goes to the create form.
function Empty({ trashCount }: { trashCount: number }) {
  const { router } = useApp();
  const [dragging, setDragging] = useState(false);

  useEffect(() => {
    // Every element entered is also left, so the drag is over the page while
    // more were entered than left.
    let depth = 0;
    const files = (event: DragEvent) => event.dataTransfer?.types.includes("Files") ?? false;
    const over = (next: number) => {
      depth = Math.max(0, next);
      setDragging(depth > 0);
    };
    const onDrag = (event: DragEvent) => {
      if (!files(event)) return;
      event.preventDefault();
      if (event.type === "dragenter") over(depth + 1);
    };
    const onLeave = (event: DragEvent) => {
      if (files(event)) over(depth - 1);
    };
    const onDrop = (event: DragEvent) => {
      if (files(event)) event.preventDefault();
      over(0);
    };
    document.addEventListener("dragenter", onDrag);
    document.addEventListener("dragover", onDrag);
    document.addEventListener("dragleave", onLeave);
    document.addEventListener("drop", onDrop);
    // The page's own events do not tell the paths.
    const stop = onFileDrop(({ paths }) => {
      if (paths.length === 0) return;
      keepDrop(paths);
      router.navigate(artifactNewPath());
    });
    return () => {
      document.removeEventListener("dragenter", onDrag);
      document.removeEventListener("dragover", onDrag);
      document.removeEventListener("dragleave", onLeave);
      document.removeEventListener("drop", onDrop);
      stop();
    };
  }, [router]);

  return (
    <>
      <TopBar crumbs={[{ label: "Artifacts" }]} />
      <div className="content art-empty">
        <h1>Keep the pages your sessions produce</h1>
        <p>An artifact is a folder with an index.html or index.md.</p>
        <p>
          <a className="button button-primary" href={artifactNewPath()}>
            Upload an artifact
          </a>
        </p>
        <p className="muted">Upload a single .html or .md file, a whole folder, or a .zip. Or drop it anywhere on this page.</p>
        <p>
          <TrashLink count={trashCount} />
        </p>
      </div>
      {dragging && <div className="drop-overlay">Drop to upload</div>}
    </>
  );
}

function Filled({ data, q, tags }: { data: Listed; q: string; tags: string[] }) {
  const { router } = useApp();
  const [sort, setSort] = useState<ArtifactSort>(() => prefs.artifactSort.get());
  const [layout, setLayout] = useState<ArtifactLayout>(() => prefs.artifactLayout.get());
  const [editing, setEditing] = useState<Artifact | null>(null);
  const searchInput = useRef<HTMLInputElement>(null);
  useScreenKeys({ search: () => searchInput.current?.focus() });
  const urls = useThumbnailURLs(data.artifacts);

  const choices = tagChoices(data.tags, selectedTags(tags));
  // A tag of the address is written as the artifacts write it.
  const selected = selectedTags(tags).map((tag) => choices.find((c) => tagKey(c.name) === tagKey(tag))?.name ?? tag);
  const selectedKeys = new Set(selected.map(tagKey));
  const shown = sortArtifacts(filterArtifacts(data.artifacts, q, selected), sort);
  const filtered = isFiltered(q, selected);

  const filter = (search: string, wanted: readonly string[]) => router.replace(artifactsPath(search, wanted));
  const toggle = (tag: string) => filter(q, toggleTag(selected, tag));
  const clear = () => filter("", []);
  const total = data.artifacts.length;

  return (
    <>
      <TopBar
        crumbs={[{ label: "Artifacts" }]}
        actions={
          <>
            <TrashLink count={data.trashCount} />
            <a className="button button-primary" href={artifactNewPath()}>
              + New artifact
            </a>
          </>
        }
      />
      <div className="content">
        <header className="art-header">
          <h1>
            Artifacts <span className="group-count">{total}</span>
          </h1>
          <p className="muted">Reports, visualisations, prototypes and documents you want to keep.</p>
        </header>
        <div className="art-toolbar">
          <label className="search">
            <span aria-hidden="true">🔍</span>
            <input
              ref={searchInput}
              type="text"
              placeholder="Search title, description or tag"
              aria-label="Search artifacts"
              autoComplete="off"
              spellCheck={false}
              value={q}
              onChange={(event) => filter(event.target.value, selected)}
            />
            <kbd aria-hidden="true">/</kbd>
          </label>
          <select
            className="art-sort"
            aria-label="Sort"
            value={sort}
            onChange={(event) => {
              const value = event.target.value as ArtifactSort;
              prefs.artifactSort.set(value);
              setSort(value);
            }}
          >
            {SORTS.map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
          <div className="art-layout" role="group" aria-label="Layout">
            {(["grid", "list"] as const).map((value) => (
              <button
                key={value}
                type="button"
                className="button"
                aria-pressed={layout === value}
                onClick={() => {
                  prefs.artifactLayout.set(value);
                  setLayout(value);
                }}
              >
                {value === "grid" ? "Grid" : "List"}
              </button>
            ))}
          </div>
        </div>
        <TagRow choices={choices} total={data.tags.length} onToggle={toggle} onClear={filtered ? clear : undefined} />
        <p className="art-result muted" aria-live="polite">
          {resultLine(shown.length, total, q, selected)}
        </p>
        {shown.length === 0 ? (
          <div className="art-empty">
            <h2>No artifacts match</h2>
            <p className="muted">Try fewer tags or a different search.</p>
            <button type="button" className="button" onClick={clear}>
              Clear filters
            </button>
          </div>
        ) : (
          <div className={layout === "grid" ? "art-grid" : "art-rows"}>
            {shown.map((artifact) => (
              <ArtifactCard
                key={artifact.id}
                artifact={artifact}
                layout={layout}
                url={urls[artifact.id]}
                itemsDir={data.itemsDir}
                selected={selectedKeys}
                onToggleTag={toggle}
                onEdit={() => setEditing(artifact)}
              />
            ))}
          </div>
        )}
      </div>
      {editing && <EditDrawer artifact={editing} tags={data.tags} onClose={() => setEditing(null)} />}
    </>
  );
}
