// The screen of each route, with stand-ins until the others are built: the
// create form in S17 and the viewer, only its frame until then, in S18. Each of
// those replaces its own entry here; the file goes with the last one.

import { artifactsPath } from "../lib/router.ts";
import type { Route } from "../lib/router.ts";
import { ArtifactFrame } from "./artifacts/ArtifactFrame.tsx";
import { ArtifactList } from "./artifacts/ArtifactList.tsx";
import { TrashPage } from "./artifacts/TrashPage.tsx";
import { MessagePage } from "./message/MessagePage.tsx";
import { SessionPage } from "./session/SessionPage.tsx";
import { SessionList } from "./sessions/SessionList.tsx";
import { TopBar } from "./TopBar.tsx";

function NotBuilt({ title }: { title: string }) {
  return (
    <>
      <TopBar crumbs={[{ label: "Artifacts", href: artifactsPath() }, { label: title }]} />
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
      return <ArtifactList q={route.q} tags={route.tags} />;
    case "artifact-new":
      return <NotBuilt title="New" />;
    case "artifact-trash":
      return <TrashPage />;
    case "artifact":
      return <Artifact id={route.id} />;
  }
}
