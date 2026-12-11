// The shell around every screen (spec 01 §7): nav rail, routing, links, global
// keys, the command palette, toasts, dialogs and the errors of §7.3.

import { Component, type ReactNode, useCallback, useEffect, useLayoutEffect, useState, useSyncExternalStore } from "react";
import { mayStepHistory, shortcutFor } from "../lib/keys.ts";
import { createLatest } from "../lib/latest.ts";
import { linkAction, navSection, type Router, screenKey, sessionsPath } from "../lib/router.ts";
import { AppInfo, events, type Info, type ListResult, Sessions } from "../mygo.ts";
import { CommandPalette } from "./CommandPalette.tsx";
import { type App, AppContext, errorText, isComposing, overlays, type ScreenKeys, screenKeys } from "./context.ts";
import { cancelDialogs, DialogHost } from "./Dialogs.tsx";
import { LinkStatus } from "./ExternalLink.tsx";
import { NavRail } from "./NavRail.tsx";
import { Screen } from "./Placeholders.tsx";
import { clearToast, showToast, Toasts } from "./Toasts.tsx";
import { TopBar } from "./TopBar.tsx";

type Start = { info: Info; sessions: ListResult } | { error: string } | null;

export function Shell({ router }: { router: Router }) {
  const { route } = useSyncExternalStore(router.subscribe, router.location);
  const screen = screenKey(route);
  const [start, setStart] = useState<Start>(null);
  const [palette, setPalette] = useState(false);

  // The session list is loaded first; without it the app goes no further.
  useEffect(() => {
    let stopped = false;
    Promise.all([AppInfo.get(), Sessions.list()]).then(
      ([info, sessions]) => !stopped && setStart({ info, sessions }),
      (error) => !stopped && setStart({ error: errorText(error) }),
    );
    return () => {
      stopped = true;
    };
  }, []);

  const [latest] = useState(createLatest);
  const reloadSessions = useCallback(async () => {
    const isLatest = latest.take();
    const sessions = await Sessions.list();
    // An answer asked for before a change must not undo what a later one shows.
    if (isLatest()) setStart((s) => (s && "info" in s ? { ...s, sessions } : s));
  }, [latest]);
  useReloads(start !== null && "info" in start, reloadSessions);

  useLayoutEffect(
    () =>
      router.onScreenChange(() => {
        clearToast();
        cancelDialogs();
        setPalette(false);
      }),
    [router],
  );
  // A body, not an expression: an effect's return value is its cleanup, and some
  // webviews make scrollTo return a Promise.
  useLayoutEffect(() => {
    window.scrollTo(0, 0);
  }, [screen]);
  useLinks(router);
  useKeys(setPalette);
  useHistoryMenu();

  let content: ReactNode;
  if (start === null) {
    content = <p className="content muted">Loading…</p>;
  } else if ("error" in start) {
    content = <ErrorMessage message={start.error} />;
  } else {
    const app: App = { router, info: start.info, sessions: start.sessions, reloadSessions };
    content = (
      <AppContext value={app}>
        <ScreenBoundary key={screen}>
          <Screen route={route} />
        </ScreenBoundary>
      </AppContext>
    );
  }

  return (
    <div className="app">
      <NavRail active={navSection(route)} />
      <main className="main">{content}</main>
      {palette && <CommandPalette onClose={() => setPalette(false)} onGo={router.navigate} />}
      <DialogHost />
      <Toasts />
      <LinkStatus />
    </div>
  );
}

// The list is scanned again when the window gets the focus (gap G4), and when
// an insight has been made, which it shows of a session.
function useReloads(loaded: boolean, reloadSessions: () => Promise<void>): void {
  useEffect(() => {
    if (!loaded) return;
    const reload = () => void reloadSessions().catch((error) => showToast(`Error: ${errorText(error)}`));
    window.addEventListener("focus", reload);
    const stop = events.insightProgress.on(({ state }) => {
      if (state === "done") reload();
    });
    return () => {
      window.removeEventListener("focus", reload);
      stop();
    };
  }, [loaded, reloadSessions]);
}

// Clicks on links (spec 01 §7.2, decision B). A component that handles a click
// itself calls preventDefault.
//
// A layout effect, as is every listener of the shell: a passive effect runs
// after the first paint, and a link clicked before then would load the page
// anew instead.
function useLinks(router: Router): void {
  useLayoutEffect(() => {
    const onClick = (event: MouseEvent) => {
      if (event.defaultPrevented || !(event.target instanceof Element)) return;
      const link = event.target.closest("a[href]");
      if (!link) return;
      const action = linkAction({
        href: link.getAttribute("href") ?? "",
        base: window.location.href,
        button: event.button,
        metaKey: event.metaKey,
        ctrlKey: event.ctrlKey,
        shiftKey: event.shiftKey,
        altKey: event.altKey,
        target: link.getAttribute("target") ?? "",
        download: link.hasAttribute("download"),
      });
      if (action.kind === "default") return;
      event.preventDefault();
      const report = (error: unknown) => showToast(errorText(error));
      if (action.kind === "navigate") router.navigate(action.path);
      else if (action.kind === "window") AppInfo.openWindow(action.path).catch(report);
      else if (action.kind === "external") AppInfo.openExternal(action.url).catch(report);
    };
    document.addEventListener("click", onClick);
    return () => document.removeEventListener("click", onClick);
  }, [router]);
}

// Back and Forward of the History menu (internal/app/menu.go).
function useHistoryMenu(): void {
  useLayoutEffect(
    () =>
      events.historyStep.on((delta) => {
        if (mayStepHistory(document.activeElement as HTMLElement | null, overlays.isOpen)) window.history.go(delta);
      }),
    [],
  );
}

// The global keys (spec 01 §7.4).
function useKeys(setPalette: (update: (open: boolean) => boolean) => void): void {
  useLayoutEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const focus = document.activeElement as HTMLElement | null;
      const shortcut = shortcutFor(
        {
          key: event.key,
          metaKey: event.metaKey,
          ctrlKey: event.ctrlKey,
          altKey: event.altKey,
          shiftKey: event.shiftKey,
          isComposing: isComposing(event),
        },
        focus,
        overlays.isOpen,
      );
      if (!shortcut) return;
      if (shortcut.kind === "palette") {
        event.preventDefault();
        if (!event.repeat) setPalette((open) => !open);
        return;
      }
      // Something nearer the focus has dealt with the key.
      if (event.defaultPrevented) return;
      if (shortcut.kind === "closeOverlay") {
        event.preventDefault();
        overlays.closeTop();
        return;
      }
      for (const { current } of screenKeys) {
        const run = handlerFor(current, shortcut);
        if (run) {
          event.preventDefault();
          run();
        }
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [setPalette]);
}

function handlerFor(
  keys: ScreenKeys,
  shortcut: Exclude<NonNullable<ReturnType<typeof shortcutFor>>, { kind: "palette" | "closeOverlay" }>,
): (() => void) | undefined {
  if (shortcut.kind === "section") {
    const { section } = keys;
    return section && (() => section(shortcut.number));
  }
  return keys[shortcut.kind];
}

function ErrorMessage({ message }: { message: string }) {
  return (
    <p className="content error" role="alert">
      Error: {message}
    </p>
  );
}

// An error while rendering a screen (spec 01 §7.3). The key of the boundary is
// the screen, so another screen starts clean.
class ScreenBoundary extends Component<{ children: ReactNode }, { error: string | null }> {
  state: { error: string | null } = { error: null };

  static getDerivedStateFromError(error: unknown) {
    return { error: errorText(error) };
  }

  render() {
    if (this.state.error === null) return this.props.children;
    return (
      <>
        <TopBar crumbs={[{ label: "Sessions", href: sessionsPath() }]} />
        <ErrorMessage message={this.state.error} />
      </>
    );
  }
}
