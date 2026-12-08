// @title Hostile TSX artifact
// Synthetic hostile artifact of TestIsolation, P14: the probes of the HTML one,
// run from index.tsx through the wrapper page and the TSX runtime
// (docs/plan/04-security.md section 4).
import { useEffect } from "react";

import "./probes.js";

export default function Hostile() {
  useEffect(() => {
    (globalThis as unknown as { ccvHostile(): void }).ccvHostile();
  }, []);
  return <p>Synthetic hostile TSX artifact of TestIsolation.</p>;
}
