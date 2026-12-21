// The UI state kept in localStorage (spec 01 §7.9). An invalid stored value
// means the default.

import type { Source } from "./source.ts";

export type KeyValue = Pick<Storage, "getItem" | "setItem">;

export interface Pref<T> {
  readonly key: string;
  get(storage?: KeyValue | null): T;
  set(value: T, storage?: KeyValue | null): void;
}

// Reading the property itself throws where storage is turned off.
function local(): KeyValue | null {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
}

function pref<T>(key: string, fallback: T, stored: readonly (readonly [string, T])[]): Pref<T> {
  return {
    key,
    get(storage = local()) {
      let raw: string | null = null;
      try {
        raw = storage?.getItem(key) ?? null;
      } catch {
        // as if nothing were stored
      }
      const entry = stored.find(([text]) => text === raw);
      return entry ? entry[1] : fallback;
    },
    set(value, storage = local()) {
      const entry = stored.find(([, v]) => v === value);
      if (!entry) return;
      try {
        storage?.setItem(key, entry[0]);
      } catch {
        // a full or disabled storage loses the setting, nothing more
      }
    },
  };
}

export type ArtifactSort = "newest" | "oldest" | "title";
export type ArtifactLayout = "grid" | "list";

const onOff: readonly (readonly [string, boolean])[] = [
  ["1", true],
  ["0", false],
];

export const prefs = {
  source: pref<Source>("cc.source", "claude", [
    ["claude", "claude"],
    ["devin", "devin"],
  ]),
  summaryCollapsed: pref<boolean>("cc.summary.collapsed", false, onOff),
  railOpen: pref<boolean>("cc.rail.open", true, onOff),
  artifactSort: pref<ArtifactSort>("cc.art.sort", "newest", [
    ["newest", "newest"],
    ["oldest", "oldest"],
    ["title", "title"],
  ]),
  artifactLayout: pref<ArtifactLayout>("cc.art.layout", "grid", [
    ["grid", "grid"],
    ["list", "list"],
  ]),
  artifactTocCollapsed: pref<boolean>("cc.art.toc", false, onOff),
};
