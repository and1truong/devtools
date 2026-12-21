// The sticky top bar: breadcrumb on the left, the source switcher and the
// screen's actions on the right (spec 01 §7.1).

import { Fragment, type ReactNode } from "react";
import { sessionsPath } from "../lib/router.ts";
import { SOURCES, type Source } from "../lib/source.ts";
import { useApp } from "./context.ts";

export interface Crumb {
  label: string;
  /** Where a previous item leads; the last item is not a link. */
  href?: string;
}

export function TopBar({
  crumbs,
  subtitle,
  actions,
  source,
}: {
  crumbs: Crumb[];
  subtitle?: string;
  actions?: ReactNode;
  /** The source of sessions shown; the switcher appears when it is set. */
  source?: Source;
}) {
  return (
    <header className="topbar">
      <div className="topbar-title">
        <nav className="breadcrumb" aria-label="Breadcrumb">
          {crumbs.map((crumb, i) => {
            const last = i === crumbs.length - 1;
            return (
              <Fragment key={i}>
                {i > 0 && (
                  <span className="crumb-separator" aria-hidden="true">
                    ›
                  </span>
                )}
                {crumb.href !== undefined ? (
                  <a className="crumb" href={crumb.href}>
                    {crumb.label}
                  </a>
                ) : (
                  <span className={last ? "crumb crumb-current" : "crumb"}>{crumb.label}</span>
                )}
              </Fragment>
            );
          })}
        </nav>
        {subtitle !== undefined && <span className="topbar-subtitle">{subtitle}</span>}
      </div>
      <div className="topbar-actions">
        {source !== undefined && <SourceSwitcher source={source} />}
        {actions}
      </div>
    </header>
  );
}

/** The switch between the sources of sessions, Claude Code and Devin. */
export function SourceSwitcher({ source }: { source: Source }) {
  const { info } = useApp();
  const label = (id: Source) => info.sources.find((s) => s.id === id)?.label ?? id;
  return (
    <nav className="source-switcher" aria-label="Session source">
      {SOURCES.map((id) => (
        <a
          key={id}
          className={id === source ? "source-tab source-tab-current" : "source-tab"}
          href={sessionsPath(id)}
          aria-current={id === source ? "page" : undefined}
          draggable={false}
        >
          {label(id)}
        </a>
      ))}
    </nav>
  );
}
