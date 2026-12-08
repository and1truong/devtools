// Fixture of TestTSXArtifacts (ccviewer/e2e): a component with its own CSS, for
// --no-tailwind. The class "p-4" has a rule only where Tailwind runs.

const css = ".own { color: rgb(1, 2, 3); margin-left: 21px; }";

export default function PlainStyles() {
  return (
    <main>
      <style>{css}</style>
      <p data-probe="own" className="own">
        own style
      </p>
      <p data-probe="utility" className="p-4">
        utility class
      </p>
    </main>
  );
}
