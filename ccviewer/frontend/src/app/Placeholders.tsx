// The screen of each route.

import type { Route } from "../lib/router.ts";
import { ArtifactList } from "./artifacts/ArtifactList.tsx";
import { CreatePage } from "./artifacts/CreatePage.tsx";
import { TrashPage } from "./artifacts/TrashPage.tsx";
import { ViewerPage } from "./artifacts/ViewerPage.tsx";
import { MessagePage } from "./message/MessagePage.tsx";
import { SessionPage } from "./session/SessionPage.tsx";
import { SessionList } from "./sessions/SessionList.tsx";

export function Screen({ route }: { route: Route }) {
  switch (route.page) {
    case "sessions":
      return <SessionList source={route.source} query={route.query} />;
    case "session":
      return <SessionPage source={route.source} file={route.file} />;
    case "message":
      return <MessagePage source={route.source} file={route.file} messageId={route.messageId} />;
    case "artifacts":
      return <ArtifactList q={route.q} tags={route.tags} />;
    case "artifact-new":
      return <CreatePage />;
    case "artifact-trash":
      return <TrashPage />;
    case "artifact":
      return <ViewerPage id={route.id} />;
  }
}
