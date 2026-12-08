// What the page of one message makes of it (spec 02b section 10).

import type { Block, Message, MessageRef, Usage } from "../mygo.ts";
import { clockTime, compact, money } from "./formats.ts";

export const roleName = (role: string): string => (role === "system-prompt" ? "system prompt" : role);

const titles: Record<string, string> = {
  user: "User message",
  assistant: "Reply",
  "system-prompt": "System prompt",
};

/** "Reply at 14:05:09"; without a time there is no "at". */
export function messageTitle(role: string, time: number, locale?: string): string {
  const title = titles[role] ?? role;
  return time > 0 ? `${title} at ${clockTime(time, locale)}` : title;
}

export const tokensText = ({ input, output, cacheRead }: Usage): string =>
  `${compact(input)} in · ${compact(output)} out · ${compact(cacheRead)} cached`;

/** The cost of a reply; other messages have none. */
export const costText = ({ role, cost, unknownPrice }: Message): string =>
  role === "assistant" ? money(cost, unknownPrice) : "";

/** Model, thinking level, tokens, cost, stop reason and id, as far as there are any. */
export function infoParts(message: Message, id: string): string[] {
  return [
    message.model,
    message.effort,
    message.usage ? tokensText(message.usage) : "",
    costText(message),
    message.stopReason,
    `msg ${id}`,
  ].filter(Boolean);
}

export const neighborPreview = (preview: string): string => preview || "(tool calls only)";

/**
 * Which of the user messages the message is, or follows: its index among them,
 * or -1 for one before the first.
 */
export function currentTurn(nav: readonly MessageRef[], userMessages: readonly MessageRef[], id: string): number {
  const turns = new Map(userMessages.map((message, i) => [message.id, i]));
  let turn = -1;
  for (const message of nav) {
    turn = turns.get(message.id) ?? turn;
    if (message.id === id) return turn;
  }
  return -1;
}

/** The tool calls of a message, which have their own list, and the rest. */
export function splitBlocks(blocks: readonly Block[]): { content: Block[]; calls: Block[] } {
  const content: Block[] = [];
  const calls: Block[] = [];
  for (const block of blocks) (block.type === "tool_use" ? calls : content).push(block);
  return { content, calls };
}

/** The block with the index among those fetched whole (Sessions.MessageText). */
export function blockAt(blocks: readonly Block[], index: number): Block {
  const block = blocks.find((other) => other.index === index);
  // As the app says of what is no longer there.
  if (!block) throw new Error("not found");
  return block;
}

/** A system prompt as it was: its text, or its parts as JSON when it has several. */
export function systemPromptText(blocks: readonly Block[]): string {
  const parts = blocks.map((block) => block.text ?? `[${block.type}]`);
  return parts.length === 1 ? parts[0]! : JSON.stringify(parts, null, 2);
}
