// The screen of each route, with stand-ins until the others are built:
// artifacts in S16 to S18 (the viewer is only its frame until then). Each of
// those replaces its own entry here; the file goes with the last one.

import { artifactsPath } from "../lib/router.ts";
import type { Route } from "../lib/router.ts";
import { ArtifactFrame } from "./artifacts/ArtifactFrame.tsx";
import { MessagePage } from "./message/MessagePage.tsx";
import { SessionPage } from "./session/SessionPage.tsx";
import { SessionList } from "./sessions/SessionList.tsx";
import { TopBar } from "./TopBar.tsx";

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
      return <MessagePage file={route.file} messageId={route.messageId} />;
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
