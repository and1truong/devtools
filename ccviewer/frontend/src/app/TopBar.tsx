// The sticky top bar: breadcrumb on the left, the screen's actions on the right
// (spec 01 §7.1).

import { Fragment, type ReactNode } from "react";

export interface Crumb {
  label: string;
  /** Where a previous item leads; the last item is not a link. */
  href?: string;
}

export function TopBar({ crumbs, subtitle, actions }: { crumbs: Crumb[]; subtitle?: string; actions?: ReactNode }) {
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
      <div className="topbar-actions">{actions}</div>
    </header>
  );
}
