// Which routes the app may open in a tab of its own: the same rule as Go's
// appcore.CheckRoute (core/appcore/urls.go), with the same cases
// (core/testdata/check-route.json, read by route.test.ts and by Go's test).

// Far longer than any route of the app.
const MAX_ROUTE = 4096;

// A "%" that is not followed by two hex digits: Go's url.Parse refuses it in a
// path and in a fragment, not in a query.
const BAD_ESCAPE = /%(?![0-9A-Fa-f]{2})/;

/** True for a path of the app's own pages, with its query. */
export function checkRoute(route: string): boolean {
  // Go's len counts UTF-8 bytes, not UTF-16 units.
  if (new TextEncoder().encode(route).length > MAX_ROUTE || !route.startsWith("/") || route.startsWith("//")) return false;
  // Browsers read a backslash as a slash and drop some control characters.
  for (let i = 0; i < route.length; i++) {
    const code = route.charCodeAt(i);
    if (code <= 0x20 || code === 0x5c || code === 0x7f) return false;
  }
  const hash = route.indexOf("#");
  const fragment = hash < 0 ? "" : route.slice(hash + 1);
  const beforeFragment = hash < 0 ? route : route.slice(0, hash);
  const question = beforeFragment.indexOf("?");
  const path = question < 0 ? beforeFragment : beforeFragment.slice(0, question);
  return !BAD_ESCAPE.test(path) && !BAD_ESCAPE.test(fragment);
}
