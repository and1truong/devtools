// The entries of a transcript, loaded a page at a time (02-architecture.md
// §4.1). A page can end early, so the next one starts where the entries loaded
// end, until the total is reached.

import { useCallback, useEffect, useRef, useState } from "react";
import type { Entry } from "../../mygo.ts";
import { errorText } from "../context.ts";

const PAGE = 200;

export interface Page {
  total: number;
  entries: Entry[];
}

export interface Pages<P extends Page> {
  /** The entries from the first one on. */
  entries: Entry[];
  /** The last page received, for what comes with the entries; null before it. */
  page: P | null;
  hasMore: boolean;
  loading: boolean;
  error: string | null;
  more(): void;
  /** Loads on until an entry that matches is among them, or to the end. */
  reach(matches: (entry: Entry) => boolean): void;
}

/**
 * load reads a page. When version changes, the transcript has: what was loaded
 * is read again and replaced at once, so that what is open stays open.
 */
export function usePages<P extends Page>(load: (from: number, count: number) => Promise<P>, version = ""): Pages<P> {
  const [view, setView] = useState<{ entries: Entry[]; page: P | null; loading: boolean; error: string | null }>({
    entries: [],
    page: null,
    loading: true,
    error: null,
  });
  const state = useRef({
    entries: [] as Entry[],
    busy: false,
    stale: false,
    shown: true,
    /** The last read ended at the total. */
    complete: false,
    /** What reach is looking for. */
    wanted: null as ((entry: Entry) => boolean) | null,
  });
  const loader = useRef(load);
  loader.current = load;

  const read = useCallback(async (again: boolean) => {
    const now = state.current;
    if (now.busy) {
      now.stale ||= again;
      return;
    }
    now.busy = true;
    setView((v) => ({ ...v, loading: true, error: null }));
    try {
      const entries = again ? [] : [...now.entries];
      const wanted = again ? now.entries.length : entries.length + 1;
      // Asked each time round: reach can come while pages are being read.
      const short = () => entries.length < wanted || (now.wanted !== null && !entries.some(now.wanted));
      let page: P;
      let total: number;
      do {
        page = await loader.current(entries.length, PAGE);
        entries.push(...page.entries);
        // An empty page ends it, whatever the total says.
        total = page.entries.length > 0 ? page.total : entries.length;
      } while (short() && entries.length < total);
      now.entries = entries;
      now.complete = entries.length >= total;
      now.wanted = null;
      if (now.shown) setView({ entries, page: { ...page, total }, loading: false, error: null });
    } catch (error) {
      now.wanted = null;
      if (now.shown) setView((v) => ({ ...v, loading: false, error: errorText(error) }));
    }
    now.busy = false;
    if (now.stale && now.shown) {
      now.stale = false;
      void read(true);
    }
  }, []);

  useEffect(() => {
    state.current.shown = true;
    // With nothing loaded yet, reading again is reading the first page.
    void read(true);
    return () => {
      state.current.shown = false;
    };
  }, [read, version]);

  const more = useCallback(() => void read(false), [read]);
  const reach = useCallback(
    (matches: (entry: Entry) => boolean) => {
      const now = state.current;
      // With all of it read there is nothing to load: a read would only hand
      // the caller a new list, to ask again for what is not there, for ever.
      if (now.entries.some(matches) || (now.complete && !now.busy)) return;
      now.wanted = matches;
      void read(false);
    },
    [read],
  );
  return { ...view, hasMore: view.page !== null && view.entries.length < view.page.total, more, reach };
}
