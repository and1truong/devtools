// Answers can arrive in another order than they were asked for. A screen must
// not go back to an older one: it may predate a change the user made.

/**
 * Call take() when asking. The function it returns tells, when the answer is
 * there, whether to use it: false once the answer of a later question is used.
 */
export function createLatest() {
  let asked = 0;
  let used = 0;
  return {
    take(): () => boolean {
      const mine = ++asked;
      return () => {
        if (mine < used) return false;
        used = mine;
        return true;
      };
    },
  };
}
