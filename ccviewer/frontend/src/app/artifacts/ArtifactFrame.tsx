// The frame an artifact is viewed in (docs/plan/04-security.md R2 and R4). Its
// content is untrusted: it runs on the origin of the artifact files, which is
// not the app's, so it has no bridge to Go and cannot read the app's page. The
// sandbox leaves out every allow-top-navigation, so it cannot take the window
// elsewhere. TestIsolationSpike proves these attributes in the real webview:
// run it again after any change here.

const SANDBOX =
  "allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads";

export function ArtifactFrame({ filesBase, id }: { filesBase: string; id: string }) {
  return (
    <iframe
      className="artifact-frame"
      title={id}
      sandbox={SANDBOX}
      referrerPolicy="no-referrer"
      src={`${filesBase}/a/${id}/`}
    />
  );
}
