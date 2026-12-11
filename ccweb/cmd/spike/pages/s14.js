"use strict";
const $ = (id) => document.getElementById(id);
const i = Number(new URLSearchParams(location.search).get("i") || "1");
$("n").textContent = String(i);

function report(probe, result) {
  const url = "/report/" + encodeURIComponent(probe) + "/" + encodeURIComponent(String(result).slice(0, 400));
  return fetch(url, { cache: "no-store" }).catch(() => {});
}

const es = new EventSource("/events?p=S14-es-" + i);
es.addEventListener("hello", () => {
  $("state").textContent = "EventSource open";
});

$("next").addEventListener("click", () => {
  window.open("/s14?i=" + (i + 1), "_blank");
});

setTimeout(async () => {
  const t0 = performance.now();
  const ac = new AbortController();
  const timer = setTimeout(() => ac.abort(), 8000);
  let text;
  try {
    await fetch("/rpc-test?p=S14-fetch-" + i, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "[]",
      signal: ac.signal,
    });
    text = "fetch ok in " + Math.round(performance.now() - t0) + " ms";
  } catch (e) {
    text = "STALLED or failed after " + Math.round(performance.now() - t0) + " ms (" + e.name + ")";
  }
  clearTimeout(timer);
  $("state").textContent = text;
  // When the connection pool is full this report waits too; it goes out once a tab is closed.
  report("S14-tab-" + i, text);
}, 1500);
