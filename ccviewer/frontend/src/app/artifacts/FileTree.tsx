// The files of a folder or zip about to be uploaded, the entry marked (spec 09
// line 71). The app sends 60 paths at most.

import { treeRows } from "../../lib/createForm.ts";

export function FileTree({ files, entry, total }: { files: string[]; entry: string; total: number }) {
  return (
    <ul className="file-tree" aria-label="Files">
      {treeRows(files, entry).map((row) => (
        <li
          key={row.path}
          className={row.entry ? "file-tree-entry" : row.folder ? "muted" : undefined}
          style={{ paddingLeft: `${6 + row.depth * 14}px` }}
          aria-current={row.entry || undefined}
        >
          {row.name}
          {row.folder && "/"}
        </li>
      ))}
      {total > files.length && <li className="muted">… {total - files.length} more</li>}
    </ul>
  );
}
