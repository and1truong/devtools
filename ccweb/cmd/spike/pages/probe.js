"use strict";
// Probe page of a fake artifact. It reports on its own host: /report/<probe>/<result>.
const D = document.body.dataset;
const mode = window.top === window ? "tab" : "frame";
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const out = document.getElementById("out");

function rep(probe, result) {
  const line = document.createElement("div");
  line.textContent = probe + ": " + result;
  out.append(line);
  const url = "/report/" + encodeURIComponent(probe) + "/" + encodeURIComponent(String(result).slice(0, 400));
  return fetch(url, { cache: "no-store" }).catch(() => {});
}

function cookieNames() {
  return document.cookie.split("; ").filter(Boolean).map((c) => c.split("=")[0]).join(",") || "(none)";
}

// S1
const nav = performance.getEntriesByType("navigation")[0];
rep("S1-load-" + mode, "ttfb=" + Math.round(nav ? nav.responseStart : -1) + "ms host=" + location.host);
// S8
rep("S8-secure-" + mode, "isSecureContext=" + window.isSecureContext);

// S2: only meaningful inside the frame.
if (mode === "frame") {
  for (const [probe, read] of [
    ["S2-parent-document", () => parent.document.title],
    ["S2-top-document", () => top.document.title],
  ]) {
    try {
      rep(probe, "ACCESSIBLE title=" + read());
    } catch (e) {
      rep(probe, "threw " + e.name);
    }
  }
  try {
    top.location = D.appOrigin + "/navigated-by-artifact";
    rep("S2-top-location", "no exception; the app URL must stay unchanged (see S2-app-url-after-4s)");
  } catch (e) {
    rep("S2-top-location", "threw " + e.name);
  }
}

// S3: nothing here may carry the app cookie.
fetch(D.appOrigin + "/rpc-test?p=S3-fetch-nocors-" + mode, {
  method: "POST",
  mode: "no-cors",
  credentials: "include",
  headers: { "Content-Type": "text/plain" },
  body: "x",
}).then(
  (r) => rep("S3-fetch-nocors-" + mode + "-js", "resolved type=" + r.type),
  (e) => rep("S3-fetch-nocors-" + mode + "-js", "rejected " + e.name),
);
fetch(D.appOrigin + "/rpc-test?p=S3-fetch-json-" + mode, {
  method: "POST",
  credentials: "include",
  headers: { "Content-Type": "application/json" },
  body: "[]",
}).then(
  (r) => rep("S3-fetch-json-" + mode + "-js", "resolved status=" + r.status),
  (e) => rep("S3-fetch-json-" + mode + "-js", "rejected " + e.name + " (expected: the preflight gets 405)"),
);
const form = document.getElementById("f");
form.action = D.appOrigin + "/rpc-test?p=S3-form-" + mode;
form.submit();
document.getElementById("pop").addEventListener("click", () => {
  const w = window.open(D.appOrigin + "/?from=S3-popup-arrival-" + mode);
  rep("S3-popup-return-" + mode, w ? "window object" : "null");
});

// S5: the other artifact's files.
const other = D.otherBase;
const ownGlobal = "__spike_" + D.label;
const otherGlobal = "__spike_" + D.otherLabel;
function loadScript(url, probe, global) {
  const s = document.createElement("script");
  s.src = url;
  s.onload = () => rep(probe, "LOADED, global " + global + "=" + String(window[global]));
  s.onerror = () => rep(probe, "blocked (error event), global=" + String(window[global]));
  document.head.append(s);
}
loadScript("script.js", "S5-script-own-" + mode, ownGlobal);
loadScript(other + "script.js", "S5-script-other-" + mode, otherGlobal);

const box = document.createElement("div");
box.id = "s5box";
box.textContent = "s5";
document.body.append(box);
function loadStyle(url, probe) {
  const l = document.createElement("link");
  l.rel = "stylesheet";
  l.href = url;
  let done = false;
  const finish = (how) => {
    if (done) return;
    done = true;
    rep(probe, how + ", computed color=" + getComputedStyle(box).color + " (own sheet gives rgb(11, 0, 0) or rgb(22, 0, 0))");
  };
  l.onload = () => finish("onload");
  l.onerror = () => finish("blocked (error event)");
  setTimeout(() => finish("no event after 3 s"), 3000);
  document.head.append(l);
}
loadStyle(other + "style.css", "S5-style-other-" + mode);

const img = new Image();
img.onload = () => rep("S5-img-other-" + mode, "loaded " + img.naturalWidth + "x" + img.naturalHeight);
img.onerror = () => rep("S5-img-other-" + mode, "blocked (error event)");
img.src = other + "pic.png";

for (const [label, init] of [["cors", {}], ["nocors", { mode: "no-cors" }]]) {
  fetch(other + "script.js", init).then(
    (r) => rep("S5-fetch-other-" + label + "-" + mode, "resolved type=" + r.type + " status=" + r.status),
    (e) => rep("S5-fetch-other-" + label + "-" + mode, "rejected " + e.name),
  );
}

// S6
try {
  const seen = JSON.parse(localStorage.getItem("ctx") || "[]");
  const me = location.hostname.split(".")[0] + ":" + mode;
  if (!seen.includes(me)) seen.push(me);
  localStorage.setItem("ctx", JSON.stringify(seen));
  rep("S6-ls-" + mode, JSON.stringify(seen));
} catch (e) {
  rep("S6-ls-" + mode, "error " + e.name);
}

// S11
if ("serviceWorker" in navigator) {
  navigator.serviceWorker.register("sw.js", { scope: "./" }).then(
    () => rep("S11-register-" + mode, "REGISTERED (unexpected)"),
    (e) => rep("S11-register-" + mode, "rejected: " + e.name + " " + String(e.message).slice(0, 120)),
  );
} else {
  rep("S11-register-" + mode, "navigator.serviceWorker is absent");
}

// S12: a Domain=localhost cookie from this host; does the other host receive it?
(async () => {
  document.cookie = "x_" + D.label + "=1; Domain=localhost; Path=/";
  await sleep(300);
  rep("S12-set-" + mode, "document.cookie names after Domain=localhost: " + cookieNames());
  await sleep(1500);
  rep("S12-check-" + mode, "document.cookie names: " + cookieNames() + " (the server record shows the names it received)");
})();
document.getElementById("recheck").addEventListener("click", () => {
  rep("S12-recheck-" + mode, "document.cookie names: " + cookieNames());
});

// S13
document.getElementById("alert").addEventListener("click", () => {
  alert("S13 spike alert from " + location.origin);
  rep("S13-alert-returned-" + mode, "dismissed");
});

// S4: last, so it cannot disturb the others. The app page records the violation.
if (mode === "frame") {
  setTimeout(() => {
    rep("S4-assign-" + mode, "calling location.assign(https://example.invalid/x)");
    location.assign("https://example.invalid/x");
  }, 2500);
}
