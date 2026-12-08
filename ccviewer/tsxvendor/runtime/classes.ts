// Every token of a source that could be a class name (spec 10 section 9.4).
// Tailwind makes nothing of one that is not a class, so too many is harmless
// and too few leaves an element without its style.

const patterns = [
  // Between spaces and quotes: "hover:bg-red-500/70", "[&>*]:p-2".
  /[^\s"'`]+/g,
  // Next to code or markup.
  /[^\s"'`<>=(){},;$]+/g,
  // With quotes inside the brackets: "content-['x']", "bg-[url('a.png')]".
  /[^\s"'`<>{};]*\[[^\s\]]*\][^\s"'`<>{};]*/g,
];

export function classCandidates(source: string): string[] {
  const found = new Set<string>();
  for (const pattern of patterns) {
    for (const [token] of source.matchAll(pattern)) {
      found.add(token);
      // "underline:" as the key of an object, a class at the end of a sentence.
      found.add(token.replace(/[:.?]+$/, ""));
    }
  }
  found.delete("");
  return [...found];
}
