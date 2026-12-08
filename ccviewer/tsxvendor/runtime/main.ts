// The script of the wrapper page of a TSX artifact: it fetches the entry and
// what it imports, compiles them here and renders the component (spec 10
// section 10). It runs only in the page of an artifact, never in the app's.

import type * as ReactTypes from "react";
import type * as ReactDOMClient from "react-dom/client";

import { CompileError, isReactModule, vendorFile, walk } from "../../../tools/tsx-artifact/analyze";
import { classCandidates } from "./classes";
import {
  describeError,
  entryPath,
  fetchReader,
  noComponentMessage,
  packageModule,
  pickComponent,
  problemReport,
  runModules,
  type Shown,
} from "./loader";
import { markReady, showOverlay } from "./overlay";
import { startTailwind } from "./tailwind";

// The vendor files are next to this one.
const vendor = new URL(".", import.meta.url);

window.addEventListener("error", (event) => {
  // A notice of the layout engine, not an error of the artifact.
  if (event.message.startsWith("ResizeObserver loop")) return;
  showOverlay("Runtime error", describeError(event.error ?? event.message));
});
window.addEventListener("unhandledrejection", (event) => {
  showOverlay("Unhandled promise rejection", describeError(event.reason));
});

const meta = (name: string) => document.querySelector(`meta[name="${name}"]`)?.getAttribute("content") ?? "";

async function boot(): Promise<void> {
  const read = fetchReader(new URL(".", document.baseURI));
  const graph = await walk(entryPath(meta("artifact-entry")), read);
  const [problem] = graph.problems;
  if (problem) {
    // The text of a file that did not compile is not in the graph.
    const source = problem.kind === "syntax" ? await read(problem.file) : undefined;
    const { title, message } = problemReport(problem, source);
    showOverlay(title, message);
    return;
  }

  // React comes through the import map: whoever imports it gets this copy.
  const { __packages } = (await import("react")) as unknown as typeof import("../entries/react");
  const packages = new Map<string, unknown>();
  for (const node of graph.modules.values()) {
    for (const dependency of node.deps.values()) {
      if (dependency.type !== "package" || packages.has(dependency.name)) continue;
      const { name } = dependency;
      const exports = isReactModule(name)
        ? __packages[name as keyof typeof __packages]
        : ((await import(new URL(vendorFile(name), vendor).href)) as object);
      packages.set(name, packageModule(name, exports as object));
    }
  }

  if (meta("artifact-tailwind") !== "off") {
    try {
      const sources = [...graph.modules.values()].map((node) => node.source);
      await startTailwind(new URL("tailwind.js", vendor), classCandidates(sources.join("\n")));
    } catch (error) {
      showOverlay("Tailwind failed", describeError(error));
      return;
    }
  }

  let exports: Record<string, unknown>;
  try {
    exports = runModules(graph, packages);
  } catch (error) {
    if (error instanceof CompileError) showOverlay("Syntax error", error.message);
    else showOverlay("Runtime error", describeError(error));
    return;
  }
  const component = pickComponent(exports);
  if (!component) {
    showOverlay("No component", noComponentMessage(exports));
    return;
  }
  render(__packages.react, __packages["react-dom/client"], component);
}

function render(React: typeof ReactTypes, client: typeof ReactDOMClient, component: Shown): void {
  const { createElement, useEffect } = React;

  class Boundary extends React.Component<{ children?: ReactTypes.ReactNode }, { failed: boolean }> {
    override state = { failed: false };
    static getDerivedStateFromError() {
      return { failed: true };
    }
    override componentDidCatch(error: unknown, info: ReactTypes.ErrorInfo) {
      showOverlay("Render error", `${describeError(error)}\n\nComponent stack:${info.componentStack ?? ""}`);
    }
    override render() {
      return this.state.failed ? null : this.props.children;
    }
  }

  // Ready: two frames after the first render is in the document.
  function Ready({ children }: { children?: ReactTypes.ReactNode }) {
    useEffect(() => {
      requestAnimationFrame(() => requestAnimationFrame(markReady));
    }, []);
    return children;
  }

  const node =
    component.type === "element"
      ? (component.value as ReactTypes.ReactElement)
      : createElement(component.value as ReactTypes.ComponentType);
  let container = document.getElementById("root");
  if (!container) {
    container = document.body.appendChild(document.createElement("div"));
    container.id = "root";
  }
  client.createRoot(container).render(createElement(Boundary, null, createElement(Ready, null, node)));
}

boot().catch((error: unknown) => showOverlay("Failed to start", describeError(error)));
