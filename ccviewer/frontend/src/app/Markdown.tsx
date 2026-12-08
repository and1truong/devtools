// Shows Markdown as React elements (spec 09 line 91). The tree of
// lib/markdown/parse.ts is the only input: no string becomes markup, and it
// holds no address that urls.ts refused.
//
// A web or mail link is an ExternalLink, and an image on the web is not loaded
// (docs/plan/04-security.md R14). A "#" link scrolls in place and leaves the
// address of the page alone (spec 09 line 93). A link to a file of the artifact
// never navigates the app's page: the artifact viewer is told of it, and
// elsewhere it does nothing.

import { createElement, type MouseEvent, type ReactNode, useMemo } from "react";
import { type Block, type Inline, type MarkdownDoc, parseMarkdown, plainText } from "../lib/markdown/parse.ts";
import { anchorIds } from "../lib/markdown/urls.ts";
import { ExternalLink } from "./ExternalLink.tsx";

const REMOVED_LINK = "Link removed: unsupported or unsafe address";

export function Markdown({ source, base, autolink = false }: { source: string; base?: string; autolink?: boolean }) {
  const doc = useMemo(() => parseMarkdown(source, { base, autolink }), [source, base, autolink]);
  return <MarkdownBody doc={doc} />;
}

/**
 * For a screen that also needs the headings of the document. onFile is called
 * with the address of a link to a file of the artifact.
 */
export function MarkdownBody({ doc, onFile }: { doc: MarkdownDoc; onFile?: (href: string) => void }) {
  return (
    <div className="markdown" onClick={(event) => onClick(event, onFile)}>
      {blocks(doc.blocks)}
    </div>
  );
}

function onClick(event: MouseEvent<HTMLDivElement>, onFile: ((href: string) => void) | undefined): void {
  const link = (event.target as Element).closest("a[data-link]");
  const kind = link?.getAttribute("data-link");
  if (!link || kind === "web") return;
  // Before the shell's listener, which then leaves the click alone.
  event.preventDefault();
  const href = link.getAttribute("href") ?? "";
  if (kind === "anchor") scrollToAnchor(event.currentTarget, href);
  else if (kind === "file") onFile?.(href);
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

// linked marks what is inside a link, which can hold no other.
function inlines(nodes: Inline[], linked = false): ReactNode[] {
  return nodes.map((node, index) => <InlineNode key={index} node={node} linked={linked} />);
}

function InlineNode({ node, linked }: { node: Inline; linked: boolean }): ReactNode {
  switch (node.type) {
    case "text":
      return node.text;
    case "break":
      return <br />;
    case "code":
      return <code>{node.text}</code>;
    case "strong":
      return <strong>{inlines(node.children, linked)}</strong>;
    case "em":
      return <em>{inlines(node.children, linked)}</em>;
    case "del":
      return <del>{inlines(node.children, linked)}</del>;
    case "link":
      if (node.target === null) {
        return (
          <span className="markdown-removed" title={REMOVED_LINK}>
            {inlines(node.children)}
          </span>
        );
      }
      if (node.target.kind === "web") {
        return (
          <ExternalLink href={node.target.href} text={plainText(node.children)} title={node.title}>
            {inlines(node.children, true)}
          </ExternalLink>
        );
      }
      return (
        <a
          href={node.target.href}
          data-link={node.target.kind}
          title={node.title || undefined}
          rel="noopener noreferrer"
        >
          {inlines(node.children, true)}
        </a>
      );
    case "image":
      if (node.src === null) return `[image: ${node.alt}]`;
      if (node.remote) return <RemoteImage src={node.src} alt={node.alt} title={node.title} linked={linked} />;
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

// An image on the web is named and not loaded: the app's page asks the network
// for nothing. Inside a link there is no second link, and no host that the
// text of the outer one would then seem to claim.
function RemoteImage({ src, alt, title, linked }: { src: string; alt: string; title: string; linked: boolean }) {
  const { host } = new URL(src);
  return (
    <span className="image-chip">
      🖼 {alt || "image"} · remote image not loaded
      {!linked && (
        <>
          {" · "}
          <ExternalLink href={src} text={host} title={title}>
            {host}
          </ExternalLink>
        </>
      )}
    </span>
  );
}
