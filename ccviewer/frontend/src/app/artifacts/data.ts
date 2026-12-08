// What the artifact screens ask of Go, and how they hear of changes.

import { useEffect, useState } from "react";
import { createLatest } from "../../lib/latest.ts";
import { artifactsPath } from "../../lib/router.ts";
import { AppInfo, type Artifact } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { showToast } from "../Toasts.tsx";

const listeners = new Set<() => void>();

/** Called after every change to an artifact, also by an Undo that comes late. */
export function artifactsChanged(): void {
  for (const listener of listeners) listener();
}

/**
 * What load answers, asked on arrival, after every change, and when the window
 * gets the focus, another window may have changed something. load must be the
 * same function at every render.
 */
export function useArtifactData<T>(load: () => Promise<T>): { data: T | null; error: string } {
  const [state, setState] = useState<{ data: T | null; error: string }>({ data: null, error: "" });
  useEffect(() => {
    let stopped = false;
    let loaded = false;
    const latest = createLatest();
    const reload = () => {
      const isLatest = latest.take();
      load().then(
        (data) => {
          if (stopped || !isLatest()) return;
          loaded = true;
          setState({ data, error: "" });
        },
        (error: unknown) => {
          if (stopped || !isLatest()) return;
          // What is shown stays; without it the screen has only the error.
          if (loaded) showToast(`Error: ${errorText(error)}`);
          else setState({ data: null, error: errorText(error) });
        },
      );
    };
    reload();
    listeners.add(reload);
    window.addEventListener("focus", reload);
    return () => {
      stopped = true;
      listeners.delete(reload);
      window.removeEventListener("focus", reload);
    };
  }, [load]);
  return state;
}

/** The addresses of the pages of the HTML artifacts, for their thumbnails. */
export function useThumbnailURLs(artifacts: readonly Artifact[]): Record<string, string> {
  // One string, so that a reload with the same artifacts asks nothing.
  const wanted = artifacts
    .filter((artifact) => artifact.kind === "html")
    .map((artifact) => artifact.id)
    .sort()
    .join(" ");
  const [urls, setURLs] = useState<Record<string, string>>({});
  useEffect(() => {
    if (!wanted) return;
    let stopped = false;
    // Only Go knows the origin of an artifact.
    AppInfo.artifactURLs(wanted.split(" ")).then(
      (found) => !stopped && setURLs(found),
      (error: unknown) => !stopped && showToast(`Error: ${errorText(error)}`),
    );
    return () => {
      stopped = true;
    };
  }, [wanted]);
  return urls;
}

// ---- A drop on the empty list ----

let dropped: string[] = [];

/** Keeps what was dropped for the create form, which takes it once. */
export function keepDrop(paths: string[]): void {
  dropped = paths;
}

export function takeDrop(): string[] {
  const paths = dropped;
  dropped = [];
  return paths;
}

// ---- The way back from the viewer ----

let list = artifactsPath();

/** Keeps the address of the list as shown, with its search and tags. */
export function rememberList(path: string): void {
  list = path;
}

/** Where the viewer's way back leads (spec 09 lines 67 and 87). */
export const previousList = (): string => list;
