// Source folders and what the analysis says of them. analyze.test.ts runs them,
// and so does the test of the browser runtime, which must come to the same
// (spec 10 section 6).

export interface AnalyzeCase {
  name: string;
  files: Record<string, string>;
  entry?: string;
  want: {
    /** [kind, file, specifier or line]. */
    problems: [string, string, string | number][];
    files?: string[];
    bare?: string[];
  };
}

export const analyzeCases: AnalyzeCase[] = [
  {
    name: "every vendored module",
    files: {
      "index.tsx": [
        'import React from "react"',
        'import { createPortal } from "react-dom"',
        'import { createRoot } from "react-dom/client"',
        'import { Camera } from "lucide-react"',
        'import * as Charts from "recharts"',
        "export default () => <Camera a={[React, createPortal, createRoot, Charts]} />",
      ].join("\n"),
    },
    want: {
      problems: [],
      files: ["index.tsx"],
      bare: ["lucide-react", "react", "react-dom", "react-dom/client", "react/jsx-runtime", "recharts"],
    },
  },
  {
    name: "relative imports, breadth first",
    files: {
      "index.tsx": 'import a from "./lib/a"\nimport b from "./b"\nexport default [a, b]',
      "lib/a.tsx": 'import c from "../c"\nexport default c',
      "b.ts": "export default 1",
      "c/index.js": "export default 2",
      "unused.tsx": "(",
    },
    want: { problems: [], files: ["index.tsx", "lib/a.tsx", "b.ts", "c/index.js"], bare: [] },
  },
  {
    name: "the extension tried first wins",
    files: { "index.tsx": 'import "./a"', "a.js": "", "a.jsx": "", "a.ts": "", "a/index.tsx": "" },
    want: { problems: [], files: ["index.tsx", "a.ts"] },
  },
  {
    name: "a type-only import needs nothing",
    files: {
      "index.tsx": 'import type { A } from "./types"\nimport type B from "dayjs"\nexport const x = (a: A, b: B) => 1',
    },
    want: { problems: [], files: ["index.tsx"], bare: [] },
  },
  {
    name: "a syntax error does not stop the rest",
    files: {
      "index.tsx": 'import "./bad"\nimport "dayjs"\nimport "./good"',
      "bad.tsx": "const a = 1\nconst b = <div>\n",
      "good.ts": 'import "./missing"',
    },
    want: {
      problems: [
        ["unsupported-import", "index.tsx", "dayjs"],
        // Unterminated JSX is noticed where the file ends.
        ["syntax", "bad.tsx", 3],
        ["unresolved", "good.ts", "./missing"],
      ],
      files: ["index.tsx", "bad.tsx", "good.ts"],
      bare: ["dayjs"],
    },
  },
  {
    name: "outside, unresolved and a resource",
    files: { "index.tsx": 'import "../up"\nimport "./gone.ts"\nimport "./a.css"\nimport("./lazy-gone")' },
    want: {
      problems: [
        ["outside", "index.tsx", "../up"],
        ["unresolved", "index.tsx", "./gone.ts"],
        ["unsupported-import", "index.tsx", "./a.css"],
        ["unresolved", "index.tsx", "./lazy-gone"],
      ],
    },
  },
  {
    name: "a written require is an import too",
    files: { "index.jsx": 'const d = require("dayjs")\nexport default () => <p>{d}</p>' },
    entry: "index.jsx",
    want: { problems: [["unsupported-import", "index.jsx", "dayjs"]], bare: ["dayjs", "react/jsx-runtime"] },
  },
  {
    name: "import.meta cannot run",
    files: {
      "index.tsx": 'const s = "import.meta"\n\nexport const url = import.meta.url\nimport "dayjs"',
    },
    want: {
      problems: [
        ["syntax", "index.tsx", 3],
        ["unsupported-import", "index.tsx", "dayjs"],
      ],
    },
  },
  {
    name: "no entry",
    files: {},
    want: { problems: [["unresolved", "index.tsx", "index.tsx"]], files: [] },
  },
];
