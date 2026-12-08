// Tailwind 4 compiled in the page, with its default stylesheet (spec 10 section
// 9.4).

import { compile } from "tailwindcss";
import stylesheet from "tailwindcss/index.css" with { type: "text" };

// Tailwind 4 draws borders in the text color; artifacts expect the gray of
// Tailwind 3.
const borderColor = `
@layer base {
  *, ::after, ::before, ::backdrop, ::file-selector-button {
    border-color: theme(--color-gray-200);
  }
}
`;

export async function createTailwind(): Promise<{ build(candidates: string[]): string }> {
  // The stylesheet imports nothing, so no loader is needed.
  return await compile(stylesheet + borderColor);
}
