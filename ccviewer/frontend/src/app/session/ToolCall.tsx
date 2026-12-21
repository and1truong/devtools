// One tool call: "name · hint · ok", which opens to its arguments and result
// (docs/plan/03-gap-decisions.md G5 item 5). The result is the one the backend
// matched to the call by its id. On the page of one message it is open (spec
// 02b section 10).

import {
  argumentsText,
  bashCommand,
  type FetchedCall,
  fullCallSource,
  isClipped,
  shownCall,
  toolStatus,
} from "../../lib/conversation.ts";
import { type Block, Sessions } from "../../mygo.ts";
import type { Scope } from "./Conversation.tsx";
import { SubagentBlock } from "./SubagentBlock.tsx";
import { Collapsible, type Full, ShowFull, useFull } from "./Turn.tsx";

export function ToolCall({ block, scope, open = false }: { block: Block; scope: Scope; open?: boolean }) {
  const full = useFull(async (): Promise<FetchedCall> => {
    const id = block.toolUseId ?? "";
    return fullCallSource(block) === "input"
      ? { input: await Sessions.toolInput(scope.source, scope.file, id) }
      : { call: await Sessions.toolCall(scope.source, scope.file, id) };
  });
  const shown = shownCall(block, full.value);
  const status = toolStatus(shown);
  const label = (
    <>
      <span className="tool-name">{block.name}</span>
      {block.hint && <span className="tool-hint"> · {block.hint}</span>}
      <span className={`tool-status ${status === "error" ? "error" : "muted"}`}> · {status}</span>
      {isClipped(shown) && <span className="muted"> · clipped</span>}
    </>
  );
  return (
    <div className="tool-call">
      {open ? (
        <>
          <div className="muted">{label}</div>
          <ToolBody block={shown} full={full} />
        </>
      ) : (
        <Collapsible label={label}>
          <ToolBody block={shown} full={full} />
        </Collapsible>
      )}
      {block.subagent && <SubagentBlock info={block.subagent} id={block.subagent.toolUseId} scope={scope} />}
    </div>
  );
}

function ToolBody({ block, full }: { block: Block; full: Full<FetchedCall> }) {
  return (
    <>
      {block.name === "Bash" ? <Terminal block={block} /> : <Arguments block={block} />}
      {isClipped(block) && block.toolUseId && <ShowFull full={full} />}
    </>
  );
}

// A shell command with what it printed.
function Terminal({ block }: { block: Block }) {
  const { result } = block;
  const command = bashCommand(block.input) ?? block.hint ?? "";
  // A result with neither stream, as a refused command's, has its text.
  const text = result && !result.stdout && !result.stderr ? result.text : "";
  return (
    <pre className="terminal">
      <span className="terminal-command">$ {command}</span>
      {result?.stdout && `\n${result.stdout}`}
      {result?.stderr && <span className="terminal-error">{`\n${result.stderr}`}</span>}
      {text && <span className={result?.isError ? "terminal-error" : undefined}>{`\n${text}`}</span>}
    </pre>
  );
}

function Arguments({ block }: { block: Block }) {
  const input = argumentsText(block.input);
  const { result } = block;
  return (
    <>
      {(input !== null || block.inputTruncated) && (
        <div>
          <Collapsible label="arguments">
            {input === null ? <p className="muted">Too long for the page.</p> : <pre>{input}</pre>}
          </Collapsible>
        </div>
      )}
      {result && (
        <>
          <div className={result.isError ? "result-label error" : "result-label muted"}>
            {result.isError ? "error result" : "result"}
          </div>
          {result.text && <pre>{result.text}</pre>}
          {result.stdout && !result.text && <pre>{result.stdout}</pre>}
          {result.stderr && !result.text && <pre>{result.stderr}</pre>}
        </>
      )}
    </>
  );
}
