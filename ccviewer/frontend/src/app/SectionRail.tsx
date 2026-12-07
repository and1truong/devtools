// The section rail on the right of a session (spec 01 line 39, 02b line 55).
// The dock magnification, the bounce and the panel it opens come with S11.

export interface RailSection {
  id: string;
  icon: string;
  label: string;
}

export function SectionRail({
  sections,
  active,
  onSelect,
}: {
  sections: readonly RailSection[];
  active: string | null;
  onSelect(id: string): void;
}) {
  return (
    <div className="section-rail-column">
      <nav className="section-rail" aria-label="Sections">
        {sections.map((section, i) => (
          <button
            key={section.id}
            type="button"
            className="section-rail-item"
            aria-label={section.label}
            aria-pressed={section.id === active}
            data-tooltip={`${section.label} [${i + 1}]`}
            onClick={() => onSelect(section.id)}
          >
            <span aria-hidden="true">{section.icon}</span>
          </button>
        ))}
      </nav>
    </div>
  );
}
