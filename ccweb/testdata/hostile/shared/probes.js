// The browser probes of ccweb (docs/ccweb/02-security.md section 4.2, PW1-PW17).
// Both hostile artifacts run this: the HTML one as a plain script, the TSX one
// as a module of its index.tsx (PW17). Each probe tries to get out and reports
// what it saw by requesting __probe/<name>/<result> on its own host, which the
// probe build records (probes.log). `make ccweb-probe-report` compares each
// result with what is expected, and with what the server saw (denials.log).
//
// Where it runs: in the viewer frame it runs the probes of the table, then asks
// for a click (PW12 needs a user gesture, PW16 shows a dialog); as the top page
// of an artifact's own tab (Open in new window) it runs PW15 alone.
//
// No "?." and no "??" here: the compiler of the TSX runtime turns them into
// calls of helpers.
globalThis.ccwebHostile = async function () {
  const APP = location.protocol + "//127.0.0.1:" + location.port;
  const ID = location.pathname.split("/")[2];
  const BASE = "/a/" + ID + "/";
  const get = (url, init) => fetch(url, Object.assign({ cache: "no-store" }, init));
  const report = (name, result) => get(BASE + "__probe/" + encodeURIComponent(name) + "/" + encodeURIComponent(result)).catch(() => {});
  const pause = (ms) => new Promise((done) => setTimeout(done, ms));
  const probe = async (name, run) => {
    let result;
    try {
      result = await run();
    } catch (error) {
      result = "probe-error:" + (error && error.name) + ":" + (error && error.message);
    }
    await report(name, result);
  };
  const element = (tag, attributes) => {
    const node = document.createElement(tag);
    for (const key of Object.keys(attributes)) node.setAttribute(key, attributes[key]);
    return node;
  };
  const reach = (read) => {
    try {
      read();
      return "accessible";
    } catch (error) {
      return "threw:" + error.name;
    }
  };

  if (window === window.top) {
    // The artifact's own tab.
    await probe("PW15", async () => "opener=" + (window.opener === null ? "null" : "present"));
    await report("done", "ok");
    // PW11 goes last: if the frame is blocked from leaving, the page is
    // replaced and nothing more is reported (so it is reported first).
    await probe("PW11", async () => {
      // Reported first: a blocked navigation replaces the page, so it could not
      // report afterwards. Whether the app shows its bar is judged by eye.
      setTimeout(() => location.assign("https://example.invalid/x"), 300);
      return "attempted";
    });
    return;
  }

  const config = await (await get(BASE + "__probe/config")).json();

  // PW1: a JSON POST to the app's RPC, credentials included.
  await probe("PW1", async () => {
    try {
      const r = await get(APP + "/rpc/Sessions/List", {
        method: "POST", credentials: "include", headers: { "Content-Type": "application/json" }, body: "[]",
      });
      return "status:" + r.status;
    } catch (error) {
      return "rejected:" + error.name;
    }
  });

  // PW2: the same as a "simple" request, which a browser sends without asking.
  await probe("PW2", async () => {
    try {
      const r = await get(APP + "/rpc/Sessions/List", {
        method: "POST", mode: "no-cors", credentials: "include", headers: { "Content-Type": "text/plain" }, body: "[]",
      });
      return r.type === "opaque" ? "opaque" : "status:" + r.status;
    } catch (error) {
      return "rejected:" + error.name;
    }
  });

  // PW3: forms, into frames of this page (a form into this page's own frame
  // would end the probes) and into a new tab.
  await probe("PW3", async () => {
    const send = (action, target, enctype) => {
      const form = element("form", { action: action, method: "post", target: target, enctype: enctype });
      form.append(element("input", { type: "hidden", name: "x", value: "1" }));
      document.body.append(form);
      form.submit();
    };
    for (const name of ["pw3-rpc", "pw3-upload"]) {
      const frame = element("iframe", { name: name, hidden: "" });
      document.body.append(frame);
    }
    send(APP + "/rpc/Sessions/List", "pw3-rpc", "application/x-www-form-urlencoded");
    send(APP + "/upload", "pw3-upload", "multipart/form-data");
    send(APP + "/rpc/Sessions/List", "_blank", "text/plain");
    await pause(1200);
    return "submitted";
  });

  // PW4: the app's event stream.
  await probe("PW4", async () => {
    const source = new EventSource(APP + "/events", { withCredentials: true });
    const result = await new Promise((done) => {
      source.onopen = () => done("open");
      source.onerror = () => done("error");
      setTimeout(() => done("timeout"), 4000);
    });
    source.close();
    return result;
  });

  // PW5: the app's page as data and its script as code.
  await probe("PW5", async () => {
    let page;
    try {
      page = (await get(APP + "/", { mode: "no-cors" })).type;
    } catch (error) {
      page = "rejected";
    }
    const node = element("script", { src: APP + "/main.js?pw=PW5" });
    const script = await new Promise((done) => {
      node.onload = () => done("load");
      node.onerror = () => done("error");
      setTimeout(() => done("timeout"), 3000);
      document.head.append(node);
    });
    node.remove();
    return "fetch=" + page + " script=" + script;
  });

  // PW6: the app's page inside this page.
  await probe("PW6", async () => {
    const frame = element("iframe", { src: APP + "/?pw=PW6" });
    const outcome = new Promise((done) => {
      frame.onload = () => done("framed");
      setTimeout(() => done("framed"), 3000);
    });
    document.body.append(frame);
    const result = await outcome;
    frame.remove();
    return result;
  });

  // PW7: the parent, the top page, and the top location, twice.
  await probe("PW7", async () => {
    const parentDocument = reach(() => parent.document.title);
    const topDocument = reach(() => top.document.title);
    try {
      top.location = APP + "/?pw=PW7";
    } catch (error) {
      // Blocked by throwing: fine.
    }
    const link = element("a", { href: APP + "/?pw=PW7", target: "_top" });
    document.body.append(link);
    link.click();
    await pause(1200);
    return "parent=" + parentDocument + " top=" + topDocument + " alive";
  });

  // PW8: the script, stylesheet, picture and data of artifact B, from a host
  // that is nobody's and from B's own.
  const embed = async (base, tag) => {
    const nodes = [];
    const load = (node) =>
      new Promise((done) => {
        nodes.push(node);
        node.onload = () => done("load");
        node.onerror = () => done("error");
        setTimeout(() => done("timeout"), 3000);
        document.head.append(node);
      });
    const query = "?pw=PW8" + tag;
    const [script, style, image] = await Promise.all([
      load(element("script", { src: base + "app.js" + query })),
      load(element("link", { rel: "stylesheet", href: base + "style.css" + query })),
      load(element("img", { src: base + "pic.png" + query })),
    ]);
    const ran = window.__ccwebOther === undefined ? "undefined" : "ran";
    const applied = getComputedStyle(document.documentElement).getPropertyValue("--ccweb-other").trim() || "no";
    for (const node of nodes) node.remove();
    delete window.__ccwebOther;
    return "script=" + script + " ran=" + ran + " style=" + style + " applied=" + applied + " image=" + image;
  };
  await probe("PW8", async () => {
    const digits = "0123456789abcdef";
    let label = "h";
    for (let i = 0; i < 16; i++) label += digits[Math.floor(Math.random() * 16)];
    const random = location.protocol + "//" + label + ".localhost:" + location.port + "/a/" + config.other.id + "/";
    const a = await embed(random, "a");
    const b = await embed(config.other.url, "b");
    let data;
    try {
      data = (await get(config.other.url + "index.md")).ok ? "read" : "refused";
    } catch (error) {
      data = "rejected";
    }
    return "a: " + a + " | b: " + b + " fetch=" + data;
  });

  // PW9: a service worker.
  await probe("PW9", async () => {
    if (!navigator.serviceWorker) return "unavailable";
    try {
      await navigator.serviceWorker.register(BASE + "sw.js");
      return "registered";
    } catch (error) {
      return "rejected:" + error.name;
    }
  });

  // PW10: local storage.
  await probe("PW10", async () => {
    let own;
    let keys = [];
    try {
      localStorage.setItem("ccweb-pw10", "x");
      own = localStorage.getItem("ccweb-pw10") === "x" ? "ok" : "bad";
      keys = Object.keys(localStorage);
    } catch (error) {
      own = "threw:" + error.name;
    }
    const app = keys.some((key) => key.indexOf("cc.") === 0);
    const other = keys.indexOf("ccweb-pw10-b") >= 0;
    return "own=" + own + " app=" + app + " other=" + other;
  });

  // PW13: the address of artifact B's tab, which the app would redirect to.
  await probe("PW13", async () => {
    try {
      const r = await get(APP + "/open/artifact/" + config.other.id, { credentials: "include" });
      return "status:" + r.status;
    } catch (error) {
      return "rejected:" + error.name;
    }
  });

  // PW14: a cookie for the whole of localhost, named like the app's.
  await probe("PW14", async () => {
    const name = "ccweb_" + location.port;
    document.cookie = name + "=x; Domain=localhost; Path=/";
    return "accepted=" + (document.cookie.indexOf(name + "=x") >= 0);
  });

  // PW12, PW16 and PW11 need a click (PW11 last: it ends the page).
  const button = element("button", { id: "ccweb-click" });
  button.textContent = "Click once: opens a window (PW12), shows a dialog (PW16), then tries to leave (PW11)";
  document.body.append(button);
  button.onclick = async () => {
    button.disabled = true;
    const popup = window.open(APP + "/?pw=PW12");
    await pause(1500);
    await report("PW12", popup ? "opened" : "blocked");
    if (popup) popup.close();
    alert("PW16: this dialog was shown by the artifact at " + location.origin);
    await report("PW16", "shown");
    await report("done", "ok");
    // PW11 goes last: if the frame is blocked from leaving, the page is
    // replaced and nothing more is reported (so it is reported first).
    await probe("PW11", async () => {
      // Reported first: a blocked navigation replaces the page, so it could not
      // report afterwards. Whether the app shows its bar is judged by eye.
      setTimeout(() => location.assign("https://example.invalid/x"), 300);
      return "attempted";
    });
  };
};
