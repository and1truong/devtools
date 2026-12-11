// What the create form has chosen, as far as the app must be told when the
// choice goes. In the browser each choice is an upload the server keeps (at
// most four at a time) until it is imported or released: a choice that is
// replaced, cleared or left behind must be released at once, or a few
// replacements fill the places. The desktop's release does nothing.

/** Gives up the paths of a choice; a failure is of no use to anyone. */
export type Release = (paths: string[]) => Promise<unknown>;

export function createHeldChoice(release: Release) {
  let held: string[] = [];

  const give = (paths: string[]) => {
    if (paths.length > 0) void release(paths).catch(() => {});
  };

  return {
    /** The paths of the new choice; the previous one is released. */
    hold(paths: string[]): void {
      const old = held;
      held = paths;
      if (old.length !== paths.length || old.some((p, i) => p !== paths[i])) give(old);
    },
    /** The choice is gone (cleared, or the form is left): release it. */
    drop(): void {
      const old = held;
      held = [];
      give(old);
    },
    /** The choice was used (the artifact exists, the server released it): forget it. */
    settle(): void {
      held = [];
    },
  };
}
