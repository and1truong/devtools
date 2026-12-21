// The nav rail (spec 01 §7.1), with the two items in scope (decision C5).

import { artifactsPath, sessionsPath } from "../lib/router.ts";
import type { Source } from "../lib/source.ts";

export const NAV_ITEMS = [
  { section: "sessions", icon: "💬", label: "Sessions" },
  { section: "artifacts", icon: "🧩", label: "Artifacts" },
] as const;

export function navPath(section: (typeof NAV_ITEMS)[number]["section"], source: Source): string {
  return section === "sessions" ? sessionsPath(source) : artifactsPath();
}

export function NavRail({ active, source }: { active: (typeof NAV_ITEMS)[number]["section"]; source: Source }) {
  return (
    <nav className="navrail" aria-label="Main">
      {NAV_ITEMS.map((item) => (
        <a
          key={item.section}
          className="navrail-item"
          href={navPath(item.section, source)}
          draggable={false}
          aria-label={item.label}
          aria-current={item.section === active ? "page" : undefined}
          data-tooltip={item.label}
        >
          <span aria-hidden="true">{item.icon}</span>
        </a>
      ))}
    </nav>
  );
}
