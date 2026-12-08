// The frame an artifact is viewed in (docs/plan/04-security.md R2 and R4). Its
// content is untrusted: it runs on the origin of its own artifact, which is
// neither the app's nor another artifact's, so it has no bridge to Go and
// cannot read the app's page. The sandbox leaves out every
// allow-top-navigation, so it cannot take the window elsewhere. A link it opens
// is asked about first, and so is a download it starts (R3, R11). Nothing but an
// artifact origin goes into the frame (R6).
// TestIsolationSpike proves this in the real webview: run it again after any
// change here.

import { useEffect, useState } from "react";
import { artifactFrameURL } from "../../lib/frames.ts";
import { AppInfo } from "../../mygo.ts";

const SANDBOX =
  "allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads";

// What came of asking for the address of an artifact.
type Address = { id: string; url: string } | { id: string; error: string };

export function ArtifactFrame({ id }: { id: string }) {
  const [address, setAddress] = useState<Address | null>(null);
  useEffect(() => {
    let stopped = false;
    // Only Go knows the origin of an artifact.
    AppInfo.artifactURL(id).then(
      (url) => !stopped && setAddress({ id, url }),
      (error: unknown) => !stopped && setAddress({ id, error: error instanceof Error ? error.message : String(error) }),
    );
    return () => {
      stopped = true;
    };
  }, [id]);

  // Not the answer for the artifact shown before this one.
  if (address?.id !== id) return null;
  if ("error" in address) return <p className="muted">{address.error}</p>;
  if (artifactFrameURL(address.url) === null) return null;
  return (
    <iframe
      key={id}
      className="artifact-frame"
      title={id}
      sandbox={SANDBOX}
      referrerPolicy="no-referrer"
      src={artifactFrameURL(address.url)!}
    />
  );
}
