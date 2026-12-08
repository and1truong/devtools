// @title TSX runtime check
// Synthetic artifact of TestIsolationSpike/tsx_runtime. The class that the
// button adds is made of parts, so that no source names it: its style can only
// come from watching the document.
import { useState } from "react";
import { Camera } from "lucide-react";

import { greeting } from "./util";

export default function Check() {
  const [clicked, setClicked] = useState(false);
  const added = clicked ? ["bg", "emerald", "500"].join("-") : "";
  return (
    <main data-probe="title" className="p-4 font-bold">
      <Camera />
      <p>{greeting("TSX")}</p>
      <div data-probe="box" className={added}>box</div>
      <button data-probe="button" type="button" onClick={() => setClicked(true)}>Add</button>
    </main>
  );
}
