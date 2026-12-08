// The screen of each route, with a stand-in until the viewer, only its frame
// until then, is built in S18, which takes this file's last one.

import type { Route } from "../lib/router.ts";
import { ArtifactFrame } from "./artifacts/ArtifactFrame.tsx";
import { ArtifactList } from "./artifacts/ArtifactList.tsx";
import { CreatePage } from "./artifacts/CreatePage.tsx";
import { TrashPage } from "./artifacts/TrashPage.tsx";
import { MessagePage } from "./message/MessagePage.tsx";
import { SessionPage } from "./session/SessionPage.tsx";
import { SessionList } from "./sessions/SessionList.tsx";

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
      return <CreatePage />;
    case "artifact-trash":
      return <TrashPage />;
    case "artifact":
      return <Artifact id={route.id} />;
  }
}
