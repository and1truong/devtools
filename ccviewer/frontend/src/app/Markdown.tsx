// Shows Markdown as React elements (spec 09 line 91). The tree of
// lib/markdown/parse.ts is the only input: no string becomes markup, and it
// holds no address that urls.ts refused.
//
// A web or mail link is an ordinary <a>: the shell hands its click to
// AppInfo.OpenExternal. A "#" link scrolls in place and leaves the address of
// the page alone (spec 09 line 93). A link to a file of the artifact does
// nothing yet: the artifact viewer (S18) decides what it opens.

import { createElement, type MouseEvent, type ReactNode, useMemo } from "react";
import { type Block, type Inline, type MarkdownDoc, parseMarkdown } from "../lib/markdown/parse.ts";
import { anchorIds } from "../lib/markdown/urls.ts";

const REMOVED_LINK = "Link removed: unsupported or unsafe address";

export function Markdown({ source, base }: { source: string; base?: string }) {
  const doc = useMemo(() => parseMarkdown(source, { base }), [source, base]);
  return <MarkdownBody doc={doc} />;
}

/** For a screen that also needs the headings of the document. */
export function MarkdownBody({ doc }: { doc: MarkdownDoc }) {
  return (
    <div className="markdown" onClick={onClick}>
      {blocks(doc.blocks)}
    </div>
  );
}

function onClick(event: MouseEvent<HTMLDivElement>): void {
  const link = (event.target as Element).closest("a[data-link]");
  const kind = link?.getAttribute("data-link");
  if (!link || kind === "web") return;
  // Before the shell's listener, which then leaves the click alone.
  event.preventDefault();
  if (kind === "anchor") scrollToAnchor(event.currentTarget, link.getAttribute("href") ?? "");
}

// Within this document only: a page may show several with the same headings.
function scrollToAnchor(document: Element, href: string): void {
  const headings = [...document.querySelectorAll("[id]")];
  const ids = anchorIds(href);
  const target = ids.length === 0 ? document : ids.map((id) => headings.find((h) => h.id === id)).find(Boolean);
  const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  target?.scrollIntoView({ behavior: still ? "auto" : "smooth", block: "start" });
}

function blocks(list: Block[], tight = false): ReactNode[] {
  return list.map((block, index) => <BlockNode key={index} block={block} tight={tight} />);
}

function BlockNode({ block, tight }: { block: Block; tight: boolean }): ReactNode {
  switch (block.type) {
    case "heading":
      return createElement(`h${block.level}`, { id: block.id }, inlines(block.children));
    case "paragraph":
      return tight ? <>{inlines(block.children)}</> : <p>{inlines(block.children)}</p>;
    case "code":
      return (
        <pre data-lang={block.lang}>
          <code>{block.text}</code>
        </pre>
      );
    case "quote":
      return <blockquote>{blocks(block.children)}</blockquote>;
    case "list": {
      const items = block.items.map((item, index) => (
        <li key={index} className={item.task === null ? undefined : "task"}>
          {item.task !== null && <input type="checkbox" checked={item.task} disabled readOnly />}
          {blocks(item.children, block.tight)}
        </li>
      ));
      return block.ordered ? <ol start={block.start === 1 ? undefined : block.start}>{items}</ol> : <ul>{items}</ul>;
    }
    case "table": {
      const style = (column: number) => {
        const align = block.align[column];
        return align ? { textAlign: align } : undefined;
      };
      return (
        <div className="markdown-table">
          <table>
            <thead>
              <tr>
                {block.head.map((cell, column) => (
                  <th key={column} style={style(column)}>
                    {inlines(cell)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {block.rows.map((row, index) => (
                <tr key={index}>
                  {row.map((cell, column) => (
                    <td key={column} style={style(column)}>
                      {inlines(cell)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
    }
    case "rule":
      return <hr />;
  }
}

function inlines(nodes: Inline[]): ReactNode[] {
  return nodes.map((node, index) => <InlineNode key={index} node={node} />);
}

function InlineNode({ node }: { node: Inline }): ReactNode {
  switch (node.type) {
    case "text":
      return node.text;
    case "break":
      return <br />;
    case "code":
      return <code>{node.text}</code>;
    case "strong":
      return <strong>{inlines(node.children)}</strong>;
    case "em":
      return <em>{inlines(node.children)}</em>;
    case "del":
      return <del>{inlines(node.children)}</del>;
    case "link":
      if (node.target === null) {
        return (
          <span className="markdown-removed" title={REMOVED_LINK}>
            {inlines(node.children)}
          </span>
        );
      }
      return (
        <a
          href={node.target.href}
          data-link={node.target.kind}
          title={node.title || undefined}
          rel="noopener noreferrer"
        >
          {inlines(node.children)}
        </a>
      );
    case "image":
      if (node.src === null) return `[image: ${node.alt}]`;
      return (
        <img
          src={node.src}
          alt={node.alt}
          title={node.title || undefined}
          loading="lazy"
          referrerPolicy="no-referrer"
        />
      );
  }
}
