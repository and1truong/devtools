import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { Shell } from "./app/Shell.tsx";
import { createRouter } from "./lib/router.ts";
import "./styles.css";

const root = document.getElementById("root");
if (!root) throw new Error("missing #root element");

// Before the first render: it converts a legacy address.
const router = createRouter(window);

createRoot(root).render(
  <StrictMode>
    <Shell router={router} />
  </StrictMode>,
);
