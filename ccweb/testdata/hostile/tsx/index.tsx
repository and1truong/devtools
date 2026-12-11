// @title Hostile TSX artifact
// Synthetic hostile artifact of the ccweb browser probes, PW17: the probes of
// the HTML one, run from index.tsx through the wrapper page and the TSX runtime
// (docs/ccweb/02-security.md section 4.2).
import { useEffect } from "react";

import "./probes.js";

export default function Hostile() {
  useEffect(() => {
    (globalThis as unknown as { ccwebHostile(): void }).ccwebHostile();
  }, []);
  return <p>Synthetic hostile TSX artifact of the ccweb browser probes.</p>;
}
