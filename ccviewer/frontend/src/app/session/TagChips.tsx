// The tags of a session, with an input to add more (G5 item 3.1). Comma and
// Enter add what is typed, Backspace on an empty input takes the last one off.

import { useEffect, useId, useRef, useState } from "react";
import { splitTags, typedTags } from "../../lib/sessionEdit.ts";
import { sourceOfFile } from "../../lib/source.ts";
import { type Detail, Tags } from "../../mygo.ts";
import { errorText, isComposing } from "../context.ts";
import { showToast } from "../Toasts.tsx";

const MAX_TAG = 40;

export function TagChips({ detail, reload }: { detail: Detail; reload(): Promise<void> }) {
  const [tags, setTags] = useState(detail.tags);
  const [draft, setDraft] = useState("");
  const [known, setKnown] = useState<string[]>([]);
  const list = useId();

  // Changes are saved one after another, each made to what the one before it
  // stored: the call replaces all the tags.
  const stored = useRef(detail.tags);
  const queue = useRef(Promise.resolve());
  useEffect(() => {
    stored.current = detail.tags;
    setTags(detail.tags);
  }, [detail]);

  const change = (make: (tags: string[]) => string[]) => {
    queue.current = queue.current.then(async () => {
      try {
        const saved = await Tags.setSessionTags(sourceOfFile(detail.file), detail.id, make(stored.current));
        stored.current = saved.tags;
        setTags(saved.tags);
      } catch (error) {
        showToast(`Error: ${errorText(error)}`);
        return;
      }
      await reload();
    });
  };
  const add = (added: string[]) => {
    if (added.length > 0) change((now) => [...now, ...added]);
  };
  const remove = (tag: string) => change((now) => now.filter((other) => other !== tag));

  // The tags there are, to choose from.
  const suggest = () => {
    Tags.list(sourceOfFile(detail.file)).then(
      (all) => setKnown(all.map((tag) => tag.name)),
      // Only a help: a tag can be typed without it.
      () => {},
    );
  };

  return (
    <>
      {tags.map((tag) => (
        <span key={tag} className="chip">
          #{tag}
          <button type="button" className="chip-remove" aria-label={`Remove tag ${tag}`} title="Remove" onClick={() => remove(tag)}>
            ×
          </button>
        </span>
      ))}
      <input
        className="tag-input"
        aria-label="Add tag"
        placeholder="+ tag"
        list={list}
        autoComplete="off"
        spellCheck={false}
        value={draft}
        onFocus={suggest}
        onChange={(event) => {
          const typed = typedTags(event.target.value);
          add(typed.add);
          // At most 40 characters, counted as the app counts them.
          const rest = [...typed.rest];
          setDraft(rest.length > MAX_TAG ? rest.slice(0, MAX_TAG).join("") : typed.rest);
        }}
        onKeyDown={(event) => {
          if (isComposing(event.nativeEvent)) return;
          if (event.key === "Enter") {
            event.preventDefault();
            add(splitTags(draft));
            setDraft("");
          } else if (event.key === "Backspace" && draft === "" && !event.repeat) {
            event.preventDefault();
            const last = tags.at(-1);
            if (last !== undefined) remove(last);
          } else if (event.key === "Escape") {
            event.preventDefault();
            setDraft("");
            event.currentTarget.blur();
          }
        }}
      />
      <datalist id={list}>
        {known
          .filter((tag) => !tags.includes(tag))
          .map((tag) => (
            <option key={tag} value={tag} />
          ))}
      </datalist>
    </>
  );
}
