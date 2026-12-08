// What else the transcript records, by kind (spec 02b section 9.7).

import { count } from "../../lib/formats.ts";
import type { Count } from "../../mygo.ts";

export function EventsSection({ events }: { events: readonly Count[] }) {
  if (events.length === 0) return <p className="muted">No other events.</p>;
  return (
    <dl className="facts">
      {events.map((event) => (
        <div key={event.name} className="fact-row">
          <dt>{event.name}</dt>
          <dd>{count(event.count)}</dd>
        </div>
      ))}
    </dl>
  );
}
