// The nav rail (spec 01 §7.1), with the two items in scope (decision C5).

import { artifactsPath, sessionsPath } from "../lib/router.ts";

export const NAV_ITEMS = [
  { section: "sessions", icon: "💬", label: "Sessions", path: sessionsPath() },
  { section: "artifacts", icon: "🧩", label: "Artifacts", path: artifactsPath() },
] as const;

export function NavRail({ active }: { active: (typeof NAV_ITEMS)[number]["section"] }) {
  return (
    <nav className="navrail" aria-label="Main">
      {NAV_ITEMS.map((item) => (
        <a
          key={item.section}
          className="navrail-item"
          href={item.path}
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
