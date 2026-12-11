"use strict";
// Spike app page. No innerHTML, no eval: the page runs under the WR6 CSP.
const $ = (id) => document.getElementById(id);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function report(probe, result) {
  const url = "/report/" + encodeURIComponent(probe) + "/" + encodeURIComponent(String(result).slice(0, 400));
  return fetch(url, { cache: "no-store" }).catch(() => {});
}

// The probe's own request is what the server records; this asks whether it came.
async function confirmArrival(arrivalProbe, verdictProbe, since) {
  await sleep(1500);
  let seen = false;
  try {
    const r = await fetch("/seen?probe=" + encodeURIComponent(arrivalProbe) + "&since=" + since, { cache: "no-store" });
    seen = (await r.json()).seen === true;
  } catch (e) {
    return report(verdictProbe, "could not ask the server: " + e.name);
  }
  return report(verdictProbe, seen ? "opened (a request arrived)" : "blocked (no request arrived)");
}

$("ua").textContent = navigator.userAgent;
$("origin").textContent = location.origin;
$("sc").textContent = String(window.isSecureContext);

// S1, S8: the app page itself.
const nav = performance.getEntriesByType("navigation")[0];
report("S1-app-load", "ttfb=" + Math.round(nav ? nav.responseStart : -1) + "ms");
report("S8-secure-app", String(window.isSecureContext));

// S4: every CSP violation of this page, whatever the directive.
document.addEventListener("securitypolicyviolation", (e) => {
  report("S4-csp", [
    "effectiveDirective=" + e.effectiveDirective,
    "violatedDirective=" + e.violatedDirective,
    "blockedURI=" + e.blockedURI,
    "disposition=" + e.disposition,
  ].join(" | "));
});

// S2: the artifact frames must not have moved this page.
setTimeout(() => report("S2-app-url-after-4s", location.pathname + location.search), 4000);

// S6: localStorage of the app origin; the frames write theirs under their own origin.
try {
  const seen = JSON.parse(localStorage.getItem("ctx") || "[]");
  if (!seen.includes("app")) seen.push("app");
  localStorage.setItem("ctx", JSON.stringify(seen));
  report("S6-ls-app", JSON.stringify(seen));
} catch (e) {
  report("S6-ls-app", "error " + e.name);
}

// S7: this page's own POST fetch and EventSource GET.
fetch("/rpc-test?p=S7-post", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: "[]",
  credentials: "same-origin",
}).then(
  (r) => report("S7-post-js", "status " + r.status),
  (e) => report("S7-post-js", "rejected " + e.name),
);
const es = new EventSource("/events?p=S7-eventsource");
es.addEventListener("hello", () => report("S7-eventsource-js", "hello received"));
es.onerror = () => report("S7-eventsource-js", "error event");

// S8: clipboard from a click.
$("clip").addEventListener("click", () => {
  navigator.clipboard.writeText("ccweb spike").then(
    () => report("S8-clipboard", "ok"),
    (e) => report("S8-clipboard", "error " + e.name),
  );
});

// S9: window.open in three timings.
function openPopup(probe) {
  const w = window.open("/popup-target?p=" + probe + "-arrival", "_blank", "noopener,noreferrer");
  report(probe + "-return", w === null ? "null" : typeof w);
}
$("s9a").addEventListener("click", () => {
  const since = Date.now();
  openPopup("S9-direct");
  confirmArrival("S9-direct-arrival", "S9-direct", since);
});
$("s9b").addEventListener("click", async () => {
  const since = Date.now();
  await fetch("/rpc-test?p=S9-await-fetch", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "[]",
  });
  openPopup("S9-after-await");
  confirmArrival("S9-after-await-arrival", "S9-after-await", since);
});
$("s9c").addEventListener("click", async () => {
  const since = Date.now();
  await sleep(2000);
  openPopup("S9-after-2s");
  confirmArrival("S9-after-2s-arrival", "S9-after-2s", since);
});

// S10: folder input and folder drop.
const dir = $("dir");
report("S10-cancel-event-supported", String("oncancel" in dir));
dir.addEventListener("change", () => {
  const files = dir.files;
  report("S10-input", "files=" + files.length + " first=" + (files[0] ? files[0].webkitRelativePath : "none") +
    " webkitdirectory=" + dir.webkitdirectory);
});
dir.addEventListener("cancel", () => report("S10-cancel", "cancel event fired"));

async function walk(entry, stats, depth) {
  if (entry.isFile) {
    stats.files++;
    return;
  }
  stats.dirs++;
  stats.depth = Math.max(stats.depth, depth);
  const reader = entry.createReader();
  for (;;) {
    const batch = await new Promise((resolve, reject) => reader.readEntries(resolve, reject));
    if (batch.length === 0) break;
    for (const child of batch) {
      if (stats.files + stats.dirs > 5000) return;
      await walk(child, stats, depth + 1);
    }
  }
}
const drop = $("drop");
document.addEventListener("dragover", (e) => e.preventDefault());
document.addEventListener("drop", (e) => e.preventDefault());
drop.addEventListener("drop", async (e) => {
  e.preventDefault();
  // webkitGetAsEntry must be called before the first await.
  const entries = [...e.dataTransfer.items].map((item) => (item.webkitGetAsEntry ? item.webkitGetAsEntry() : null));
  const stats = { files: 0, dirs: 0, depth: 0 };
  try {
    for (const entry of entries) if (entry) await walk(entry, stats, 1);
    report("S10-drop", "items=" + entries.length + " files=" + stats.files + " dirs=" + stats.dirs + " depth=" + stats.depth);
  } catch (err) {
    report("S10-drop", "error " + err.name);
  }
});

// S13: the user's reading of the alert dialog.
for (const b of document.querySelectorAll(".s13")) {
  b.addEventListener("click", () => report("S13-dialog", b.dataset.answer));
}

// The table.
const cols = ["browser", "host", "probe", "result", "cookieSeen", "origin", "secFetchSite", "listener"];
async function refresh() {
  let rows;
  try {
    rows = await (await fetch("/results", { cache: "no-store" })).json();
  } catch (e) {
    return;
  }
  const body = $("rows");
  body.replaceChildren();
  for (const row of rows.slice().reverse()) {
    const tr = document.createElement("tr");
    for (const c of cols) {
      const td = document.createElement("td");
      td.textContent = row[c] === undefined ? "" : String(row[c]);
      tr.append(td);
    }
    body.append(tr);
  }
}
refresh();
setInterval(refresh, 1500);
