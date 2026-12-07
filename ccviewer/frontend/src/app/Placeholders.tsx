// Stand-ins until the screens are built: sessions in S9, session and message in
// S10 and S11, artifacts in S16 to S18 (the viewer is only its frame until
// then). Each of those replaces its own entry here; the file goes with the last
// one.

import { useState } from "react";
import { artifactsPath, sessionPath, sessionsPath } from "../lib/router.ts";
import type { Route } from "../lib/router.ts";
import { ArtifactFrame } from "./artifacts/ArtifactFrame.tsx";
import { useApp, useScreenKeys } from "./context.ts";
import { type RailSection, SectionRail } from "./SectionRail.tsx";
import { TopBar } from "./TopBar.tsx";

// Gap G5: the order of the rail.
const SESSION_SECTIONS: RailSection[] = [
  { id: "insights", icon: "✨", label: "Insights" },
  { id: "overview", icon: "📊", label: "Overview" },
  { id: "tools", icon: "🛠", label: "Tools" },
  { id: "models", icon: "🧮", label: "Models & tokens" },
  { id: "in-session", icon: "💬", label: "In this session" },
  { id: "events", icon: "🔔", label: "Events" },
];

function Sessions() {
  const { sessions } = useApp();
  return (
    <>
      <TopBar crumbs={[{ label: "cc sessions" }]} />
      <div className="content">
        <p className="muted">{sessions.sessions.length} sessions</p>
        <ul className="plain-list">
          {sessions.sessions.map((row) => {
            const path = sessionPath(row.file);
            const name = row.name || row.title || "(empty)";
            return <li key={row.file}>{path ? <a href={path}>{name}</a> : name}</li>;
          })}
        </ul>
      </div>
    </>
  );
}

function Session({ file, messageId }: { file: string; messageId?: string }) {
  const { sessions } = useApp();
  const [section, setSection] = useState<string | null>(null);
  useScreenKeys({
    section: (number) => setSection(SESSION_SECTIONS[number - 1]?.id ?? section),
    closePanel: () => setSection(null),
  });
  const row = sessions.sessions.find((s) => s.file === file);
  const name = row ? row.name || row.title || "(empty)" : file;
  return (
    <>
      <TopBar
        crumbs={[
          { label: "Sessions", href: sessionsPath() },
          ...(messageId === undefined
            ? [{ label: name }]
            : [{ label: name, href: sessionPath(file) ?? sessionsPath() }, { label: "message" }]),
        ]}
      />
      <div className="with-rail">
        <div className="content">
          <p className="muted">{file}</p>
          {messageId !== undefined && <p className="muted">{messageId}</p>}
        </div>
        <SectionRail sections={SESSION_SECTIONS} active={section} onSelect={setSection} />
      </div>
    </>
  );
}

function Artifacts({ title }: { title?: string }) {
  return (
    <>
      <TopBar
        crumbs={title === undefined ? [{ label: "Artifacts" }] : [{ label: "Artifacts", href: artifactsPath() }, { label: title }]}
      />
      <div className="content">
        <p className="muted">Not built yet.</p>
      </div>
    </>
  );
}

// Until S18 builds the page around the frame.
function Artifact({ id }: { id: string }) {
  const { info } = useApp();
  return <ArtifactFrame filesBase={info.filesBase} id={id} />;
}

export function Screen({ route }: { route: Route }) {
  switch (route.page) {
    case "sessions":
      return <Sessions />;
    case "session":
      return <Session file={route.file} />;
    case "message":
      return <Session file={route.file} messageId={route.messageId} />;
    case "artifacts":
      return <Artifacts />;
    case "artifact-new":
      return <Artifacts title="New" />;
    case "artifact-trash":
      return <Artifacts title="Trash" />;
    case "artifact":
      return <Artifact id={route.id} />;
  }
}
