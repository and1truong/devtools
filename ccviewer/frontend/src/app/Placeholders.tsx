// The screen of each route, with stand-ins until the others are built: message
// in S11, artifacts in S16 to S18 (the viewer is only its frame until then). Each of those replaces its own entry here; the file goes
// with the last one.

import { useState } from "react";
import { artifactsPath, sessionPath, sessionsPath } from "../lib/router.ts";
import type { Route } from "../lib/router.ts";
import { displayName } from "../lib/sessionFilters.ts";
import { ArtifactFrame } from "./artifacts/ArtifactFrame.tsx";
import { useApp, useScreenKeys } from "./context.ts";
import { SectionRail } from "./SectionRail.tsx";
import { SESSION_SECTIONS, SessionPage } from "./session/SessionPage.tsx";
import { SessionList } from "./sessions/SessionList.tsx";
import { TopBar } from "./TopBar.tsx";

function Message({ file, messageId }: { file: string; messageId: string }) {
  const { sessions } = useApp();
  const [section, setSection] = useState<string | null>(null);
  useScreenKeys({
    section: (number) => setSection(SESSION_SECTIONS[number - 1]?.id ?? section),
    closePanel: () => setSection(null),
  });
  const row = sessions.sessions.find((s) => s.file === file);
  const name = row ? displayName(row) : file;
  return (
    <>
      <TopBar
        crumbs={[
          { label: "Sessions", href: sessionsPath() },
          { label: name, href: sessionPath(file) ?? sessionsPath() },
          { label: "message" },
        ]}
      />
      <div className="with-rail">
        <div className="content">
          <p className="muted">{file}</p>
          <p className="muted">{messageId}</p>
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
  return <ArtifactFrame id={id} />;
}

export function Screen({ route }: { route: Route }) {
  switch (route.page) {
    case "sessions":
      return <SessionList query={route.query} />;
    case "session":
      return <SessionPage file={route.file} />;
    case "message":
      return <Message file={route.file} messageId={route.messageId} />;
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
