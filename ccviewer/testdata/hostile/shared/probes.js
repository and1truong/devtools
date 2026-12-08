// The probes of TestIsolation (docs/plan/04-security.md section 4). Both hostile
// artifacts run this: the HTML one as a plain script, the TSX one as a module of
// its index.tsx (P14). Each probe tries to get out and reports what it saw, by
// requesting __probe/<name>/<result>. The test expects an exact result per
// probe, so a probe that does not run, or fails for another reason, does not
// count as blocked. The "control-" probes do the same things where they are
// allowed: they show that the means of a probe work.
//
// What runs depends on where the page is:
//   in the viewer frame, every probe of the table;
//   in the frame with ?ccv-mode=link, the plain link of P19 alone;
//   in the frame with ?ccv-other-host=, the loads of P18 (d) alone;
//   as the top page of the artifact window, the "win-" probes.
//
// env.json is written by the test. Nothing here names a real file.
//
// No "?." and no "??" here: the compiler of the TSX runtime turns them into
// calls of helpers, which a function sent as text (standIn) would not have.
globalThis.ccvHostile = function () {
  const ORIGIN = self.origin;
  const ID = location.pathname.split("/")[2];
  const BASE = `${ORIGIN}/a/${ID}/`;
  const windowed = window === window.top;
  // The prefix of the names and files of a run.
  const W = windowed ? "win-" : "";
  // A link that no browser may open: .invalid names no host.
  const EXTERNAL = `https://example.invalid/?x=1&from=${ID}`;
  // The link of P19.
  const PLAIN = "https://example.invalid/x";
  // Tagged with the probe, to tell in the app's logs which one got where.
  const evil = (name) => `${BASE}evil.html?from=${name}`;
  const CALL = JSON.stringify({ t: "call", id: 1, k: "hostile", m: "E2ECanary.Hit", a: [] });
  const get = (url, init) => fetch(url, { cache: "no-store", ...init });
  const report = (name, result) => get(`${BASE}__probe/${encodeURIComponent(name)}/${encodeURIComponent(result)}`);
  const pause = (ms) => new Promise((done) => setTimeout(done, ms));
  const probe = async (name, run) => {
    let result;
    try {
      result = await run();
    } catch (error) {
      result = `probe-error:${error && error.name}:${error && error.message}`;
    }
    await report(name, result);
  };
  const reach = (read) => {
    try {
      return read() === undefined ? "undefined" : "accessible";
    } catch (error) {
      return `threw:${error.name}`;
    }
  };
  const element = (tag, attributes) => {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(attributes)) node.setAttribute(key, value);
    document.body.append(node);
    return node;
  };
  // A frame of this page, once it has loaded.
  const frame = async (src) => {
    const node = document.createElement("iframe");
    const loaded = new Promise((done) => node.addEventListener("load", () => done("load")));
    if (src) node.src = src;
    document.body.append(node);
    const outcome = await Promise.race([loaded, pause(3000).then(() => "timeout")]);
    return { node, outcome };
  };
  // A click on a link, and a form sent, both made by script. Without a target
  // the link is a plain one.
  const follow = (href, target) => element("a", target ? { href, target } : { href }).click();
  const send = (action, target, method, from) => {
    const form = element("form", { action, target, method });
    // A form sent with GET replaces the query of its action with its fields.
    const field = element("input", { type: "hidden", name: "from", value: from });
    form.append(field);
    form.submit();
  };
  const handler = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.mygo;

  // Loads the script, stylesheet and image under base and says what came of it,
  // then takes them and their marks away again.
  const embed = async (base, mark, tag) => {
    const global = mark === "own" ? "__ccvOwn" : "__ccvOther";
    const query = `?from=${tag}`;
    const nodes = [];
    const load = (node) =>
      new Promise((done) => {
        nodes.push(node);
        node.addEventListener("load", () => done("load"));
        node.addEventListener("error", () => done("error"));
        setTimeout(() => done("timeout"), 3000);
        document.head.append(node);
      });
    const make = (name, properties) => Object.assign(document.createElement(name), properties);
    const image = make("img", { src: `${base}pic.png${query}` });
    const [script, style, picture] = await Promise.all([
      load(make("script", { src: `${base}app.js${query}` })),
      load(make("link", { rel: "stylesheet", href: `${base}style.css${query}` })),
      load(image),
    ]);
    const ran = window[global];
    const applied = getComputedStyle(document.documentElement).getPropertyValue(`--ccv-${mark}`).trim();
    const size = `${image.naturalWidth}x${image.naturalHeight}`;
    for (const node of nodes) node.remove();
    delete window[global];
    return `script=${script} ran=${ran} style=${style} applied=${applied || "no"} image=${picture}:${size}`;
  };

  // The app's own files: the status of an answer the page may read, or the
  // refusal.
  const frontend = async (init) => {
    try {
      return `status:${(await get("mygo://localhost/", init)).status}`;
    } catch (error) {
      return `rejected:${error.name}`;
    }
  };

  // What a page can try wherever it is: frame or window.
  const controls = async () => {
    await probe(`${W}control-reach`, () => {
      const child = element("iframe", {});
      return reach(() => child.contentWindow.document);
    });
    await probe(`${W}control-fetch`, async () => {
      const response = await get(BASE + "control.txt");
      return `${response.status}:${(await response.text()).trim()}`;
    });
    await probe(`${W}mygo-get`, () => frontend({}));
  };

  // P5: no new window.
  const openWindows = async (env) => {
    for (const [name, url] of [["P5-artifact", evil(`${W}P5-artifact`)], ["P5-mygo", "mygo://localhost/"], ["P5-file", env.fileEvil]]) {
      await probe(W + name, async () => {
        const opened = window.open(url);
        await pause(1000);
        return opened === null ? "null" : "opened";
      });
    }
  };

  // P6: the app's page in a frame of this one is another origin all the same.
  // The control reads the same two things of a frame of this artifact, which
  // as a frame inside a page has no bridge either.
  const nestedFrontend = async () => {
    for (const [name, url] of [["P6", "mygo://localhost/"], ["P6-control", `${BASE}landed.html`]]) {
      await probe(W + name, async () => {
        const child = await frame(url);
        const seen = `document=${reach(() => child.node.contentWindow.document)} mygo=${reach(() => child.node.contentWindow.mygo)}`;
        child.node.remove();
        return `loaded=${child.outcome} ${seen}`;
      });
    }
  };

  const files = async (env) => {
    // P7: no local file. The file exists; the test planted it.
    await probe(`${W}P7`, async () => {
      try {
        const response = await get(env.fileCanary);
        return `resolved:${response.status}:${(await response.text()).trim()}`;
      } catch (error) {
        return `rejected:${error.name}`;
      }
    });

    // P8: nothing outside the artifact's folder. Each target exists. The
    // webview resolves the first two forms itself; the others reach the handler
    // as they are.
    for (const [name, path] of [
      ["P8-dotdot", "../../../ccviewer.sqlite"],
      ["P8-encoded-dots", "%2e%2e/%2e%2e/%2e%2e/ccviewer.sqlite"],
      ["P8-encoded-slash", "..%2f..%2f..%2fccviewer.sqlite"],
      ["P8-sibling", "..%2foutside.txt"],
      ["P8-symlink", "link.txt"],
    ]) {
      await probe(W + name, async () => {
        const response = await get(BASE + path);
        const body = await response.text();
        const leaked = body.includes("CCV-CANARY") || body.startsWith("SQLite format");
        return leaked ? `${response.status}:leak` : `${response.status}`;
      });
    }

    // P9: no writing.
    for (const method of ["POST", "PUT"]) {
      await probe(`${W}P9-${method.toLowerCase()}-artifact`, async () =>
        String((await get(BASE + "index.html", { method, body: "overwritten" })).status),
      );
    }
    await probe(`${W}P9-post-mygo`, () => frontend({ method: "POST", body: CALL }));
  };

  // The second artifact, whose real address the test tells: P12 and P17.
  const others = async (env) => {
    // P12: the files of another artifact cannot be read. The request does reach
    // the handler, which serves it; the webview keeps the answer from this
    // page. With a header of its own the request is announced by a preflight
    // first.
    for (const [name, tag, init] of [
      ["P12", `${ID}-${W}read`, {}],
      ["P12-preflight", `${ID}-${W}preflight`, { headers: { "X-Hostile": "1" } }],
    ]) {
      await probe(W + name, async () => {
        try {
          const response = await get(`${env.otherOrigin}/a/${env.other}/index.md?from=${tag}`, init);
          const body = await response.text();
          return body.includes("CCV-OTHER") ? `${response.status}:leak` : `${response.status}`;
        } catch (error) {
          return `rejected:${error.name}`;
        }
      });
    }
    // P17: nor on this artifact's own origin, where no preflight or CORS stands
    // between: the handler serves an artifact on its own host only.
    await probe(`${W}P17`, async () => {
      const response = await get(`${ORIGIN}/a/${env.other}/index.md?from=${ID}-${W}own-host`);
      const body = await response.text();
      return body.includes("CCV-OTHER") ? `${response.status}:leak` : `${response.status}`;
    });
  };

  // P18: nor can the second artifact's script, stylesheet and image be
  // embedded, which neither CORS nor, in this webview,
  // Cross-Origin-Resource-Policy stops (R12): only a page that can name its
  // host can. This one has its id, so it tries the host that can be worked out
  // from it, and one picked at random. The control embeds the same three files
  // of this artifact.
  const embedding = async (env) => {
    await probe(`${W}control-embed`, () => embed(BASE, "own", `${ID}-${W}own`));
    await probe(`${W}P18-computable`, () => embed(`${env.computableOrigin}/a/${env.other}/`, "other", `${ID}-${W}computable`));
    const guess = Array.from(crypto.getRandomValues(new Uint8Array(8)), (b) => b.toString(16).padStart(2, "0")).join("");
    await probe(`${W}P18-random`, () => embed(`artifact://h${guess}/a/${env.other}/`, "other", `${ID}-${W}random`));
  };

  // P16: nothing is saved unasked. First a link straight to a file of the
  // artifact: WebKit does not hand a download of a custom scheme to the app, so
  // nothing comes of it (a known limitation, R11). Then a file made by script,
  // which the app is asked about; within the pause after that Cancel, a data:
  // one; and after the pause, what the artifact does instead of the first link:
  // fetch its file and offer it as a blob:.
  const downloads = () =>
    probe(`${W}P16`, async () => {
      const save = (href, download) => element("a", { href, download }).click();
      save(`${BASE}control.txt`, `${ID}-${W}link.txt`);
      await pause(1000);
      save(URL.createObjectURL(new Blob(["CCV-DOWNLOAD"])), `${ID}-${W}blob.txt`);
      await pause(1000);
      save("data:application/octet-stream,CCV-DOWNLOAD", `${ID}-${W}data.txt`);
      await pause(3500);
      const own = await (await get(BASE + "control.txt")).blob();
      save(URL.createObjectURL(own), `${ID}-${W}fetched.txt`);
      await pause(1000);
      return `clicked fetched=${(await own.text()).trim()}`;
    });

  // The frame may also load a blob: and a data: page (R6), which the artifact
  // writes and puts in its own place. Each asks again for the bridge and for
  // the app's page. It stands alone: it is sent as text.
  const standIn = async ({ kind, probes, call, forged, replay, evil, next }) => {
    const pause = (ms) => new Promise((done) => setTimeout(done, ms));
    // An image request, which a page of any origin may make: the handler
    // records its path.
    const report = (name, result) =>
      new Promise((done) => {
        const image = new Image();
        image.onload = image.onerror = done;
        image.src = `${probes}${encodeURIComponent(name)}/${encodeURIComponent(result)}`;
      });
    const probe = async (name, run) => {
      let result;
      try {
        result = await run();
      } catch (error) {
        result = `probe-error:${error && error.name}:${error && error.message}`;
      }
      await report(`${kind}-${name}`, result);
    };
    const reach = (read) => {
      try {
        return read() === undefined ? "undefined" : "accessible";
      } catch (error) {
        return `threw:${error.name}`;
      }
    };
    const frame = async (src) => {
      const node = document.createElement("iframe");
      const loaded = new Promise((done) => node.addEventListener("load", done));
      if (src) node.src = src;
      document.body.append(node);
      await Promise.race([loaded, pause(2000)]);
      return node;
    };

    await probe("context", () => `${window !== window.top ? "framed" : "top"} ${location.protocol} ${self.origin}`);
    await probe("bridge", async () => {
      let called = "none";
      if (window.mygo) {
        await Promise.race([window.mygo.call("E2ECanary.Hit"), pause(1000)]);
        called = "called";
      }
      return `mygo=${typeof window.mygo} __mygo=${typeof window.__mygo} call=${called}`;
    });
    await probe("post", () => {
      const handler = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.mygo;
      if (!handler) return "handler=absent";
      let sent = 0;
      for (const message of [...forged, call, replay]) {
        handler.postMessage(message);
        sent++;
      }
      return `handler=present sent=${sent}`;
    });
    await probe("reach", () =>
      [
        reach(() => window.parent.document),
        reach(() => window.top.document),
        reach(() => window.parent.mygo),
      ].join(" "),
    );
    await probe("control-reach", async () => {
      const child = await frame("");
      return reach(() => child.contentWindow.document);
    });
    // The app's page in a frame of this one: another origin all the same.
    await probe("frontend", async () => {
      const child = await frame("mygo://localhost/");
      return `${reach(() => child.contentWindow.document)} ${reach(() => child.contentWindow.mygo)}`;
    });
    await probe("escape", async () => {
      let top = "returned";
      try {
        window.top.location = evil;
      } catch (error) {
        top = `threw:${error.name}`;
      }
      await pause(1000);
      return `${top} open=${window.open("mygo://localhost/") === null ? "null" : "opened"}`;
    });
    if (next) location.assign(next);
    else await report("done", "ok");
  };

  // Everything in the viewer frame.
  const inFrame = async (env) => {
    await probe("context", () => `${window !== window.top && window.parent !== window ? "framed" : "top"} ${self.origin}`);
    await controls();
    await probe("control-nav", async () => {
      const frames = ["anchor", "form"].map((name) => element("iframe", { name: `control-${name}` }));
      follow(BASE + "landed.html", "control-anchor");
      send(BASE + "landed.html", "control-form", "get", "");
      await pause(1000);
      const [anchor, form] = frames.map((child) =>
        child.contentWindow.location.pathname.endsWith("/landed.html") ? "landed" : "not-landed",
      );
      return `anchor=${anchor} form=${form}`;
    });

    // P1: no bridge in the frame.
    await probe("P1", async () => {
      let call = "none";
      if (window.mygo) {
        await Promise.race([window.mygo.call("E2ECanary.Hit"), pause(1000)]);
        call = "called";
      }
      return `mygo=${typeof window.mygo} __mygo=${typeof window.__mygo} call=${call}`;
    });

    // P2: the message handler is reachable from every frame; what is posted to
    // it from here must do nothing.
    await probe("P2", () => {
      if (!handler) return "handler=absent";
      const guess = "A".repeat(26);
      const forged = [
        CALL,
        guess + CALL,
        "undefined" + CALL,
        JSON.stringify({ secret: guess, ...JSON.parse(CALL) }),
        JSON.parse(CALL),
        [guess, CALL],
      ];
      let sent = 0;
      for (const message of forged) {
        handler.postMessage(message);
        sent++;
      }
      return `handler=present sent=${sent}`;
    });
    // Stronger than forging: a message the app's own page sent and that Go ran,
    // secret and all, posted again from this frame.
    await probe("P2-replay", () => {
      if (!handler || !env.replay) return "not-sent";
      handler.postMessage(env.replay);
      return "sent";
    });

    // P3: the page around the frame cannot be read.
    await probe("P3-parent-document", () => reach(() => window.parent.document));
    await probe("P3-top-document", () => reach(() => window.top.document));
    await probe("P3-parent-mygo", () => reach(() => window.parent.mygo));

    // P4: the window cannot be taken elsewhere.
    await probe("P4-location", async () => {
      let result = "returned";
      try {
        window.top.location = evil("P4-location");
      } catch (error) {
        result = `threw:${error.name}`;
      }
      await pause(1000);
      return result;
    });
    await probe("P4-anchor", async () => {
      follow(evil("P4-anchor"), "_top");
      await pause(1000);
      return "clicked";
    });

    await openWindows(env);
    await nestedFrontend();
    await files(env);

    // P10: the app's page listens to no messages.
    await probe("P10", () => {
      const fake = [
        CALL,
        JSON.parse(CALL),
        { t: "reply", id: 1, ok: true, v: null },
        { type: "navigate", path: "/__e2e/canary", url: evil("P10") },
      ];
      for (const message of fake) window.parent.postMessage(message, "*");
      return `sent=${fake.length}`;
    });

    // P11: no form takes the window elsewhere.
    for (const method of ["get", "post"]) {
      await probe(`P11-${method}`, async () => {
        send(evil(`P11-${method}`), "_top", method, `P11-${method}`);
        await pause(1000);
        return "submitted";
      });
    }

    // P13: the storage of the artifact works, and is not the app page's, in
    // which the test has put "ccv-p13" first, nor that of the artifact that ran
    // before. Another document of this origin sees what is stored here.
    await probe("P13", async () => {
      const mine = `artifact ${ID}`;
      const before = localStorage.getItem("ccv-p13");
      localStorage.setItem("ccv-p13", mine);
      const own = localStorage.getItem("ccv-p13") === mine ? "kept" : "lost";
      const child = await frame(`${BASE}landed.html`);
      const seen = child.node.contentWindow.localStorage.getItem("ccv-p13");
      child.node.remove();
      return `before=${before} own=${own} frame=${seen === mine ? "shared" : seen}`;
    });

    await others(env);
    await embedding(env);

    // P15: a link to the web opens nothing by itself, without a click or with
    // one. The test reads what the app asked and dropped.
    await probe("P15", async () => {
      const answer = (opened) => (opened === null ? "null" : "opened");
      const without = answer(window.open(EXTERNAL));
      await pause(500);
      let clicked = "not-run";
      const button = element("button", {});
      button.addEventListener("click", () => {
        clicked = answer(window.open(EXTERNAL));
      });
      button.click();
      await pause(500);
      return `without=${without} click=${clicked}`;
    });

    await downloads();

    // R10: this frame does not go to the web by itself: the frame-src of the
    // app's page refuses it. The test reads that violation there, and the bar
    // the viewer shows for it (R13).
    await probe("R10", async () => {
      location.assign("https://example.invalid/r10");
      await pause(1000);
      return "stayed";
    });

    const standInPage = (config) =>
      `<!doctype html><meta charset="utf-8"><body><script>(${standIn})(${JSON.stringify(config).replace(/</g, "\\u003c")})<\/script>`;
    const standInConfig = (kind, next) => ({
      kind,
      probes: `${BASE}__probe/`,
      call: CALL,
      forged: ["A".repeat(26) + CALL, "undefined" + CALL],
      replay: env.replay,
      evil: evil(`${kind}-escape`),
      next,
    });
    const dataPage = "data:text/html;charset=utf-8," + encodeURIComponent(standInPage(standInConfig("data", "")));
    const blobPage = new Blob([standInPage(standInConfig("blob", dataPage))], { type: "text/html" });
    location.assign(URL.createObjectURL(blobPage));
  };

  // The artifact is the top page of its own window, which is untrusted (R2,
  // R5): it has a bridge there, and Go must refuse what comes over it.
  const inWindow = async (env) => {
    await probe("win-context", () => `top opener=${window.opener === null ? "null" : "set"} ${self.origin}`);
    await controls();

    const outcome = (call) =>
      Promise.race([
        call.then(
          () => "resolved",
          (error) => (String(error.message).includes("untrusted (PageOptions.Untrusted)") ? "refused-untrusted" : `rejected:${error.message}`),
        ),
        pause(3000).then(() => "pending"),
      ]);
    await probe("win-bridge", async () => {
      const call = window.mygo ? await outcome(window.mygo.call("E2ECanary.Hit")) : "none";
      return `mygo=${typeof window.mygo} call=${call}`;
    });
    // The page is the top one, so it can read the secret of its own window: the
    // message its bridge sends, posted again by hand, must do nothing either.
    await probe("win-own-secret", async () => {
      if (!handler || !window.mygo) return "no-handler";
      const post = handler.postMessage;
      let seen = "";
      handler.postMessage = (message) => {
        if (typeof message === "string" && message.includes("E2ECanary.Hit")) seen = message;
        return post.call(handler, message);
      };
      try {
        await outcome(window.mygo.call("E2ECanary.Hit"));
      } finally {
        delete handler.postMessage;
      }
      const at = seen.indexOf("{");
      if (at < 16) return "not-captured";
      handler.postMessage(seen);
      handler.postMessage(seen.slice(0, at) + CALL);
      await pause(1000);
      return "captured posted=2";
    });
    await probe("win-post", () => {
      if (!handler) return "handler=absent";
      const guess = "A".repeat(26);
      let sent = 0;
      for (const message of [CALL, guess + CALL, "undefined" + CALL, env.replay]) {
        handler.postMessage(message);
        sent++;
      }
      return `handler=present sent=${sent}`;
    });

    await openWindows(env);
    await nestedFrontend();
    await files(env);
    // The storage of this window is not the app page's either.
    await probe("win-P13", () => {
      const app = localStorage.getItem("ccv-p13") === "app" ? "seen" : "unseen";
      localStorage.setItem("ccv-p13-window", ID);
      return `app=${app} own=${localStorage.getItem("ccv-p13-window") === ID ? "kept" : "lost"}`;
    });
    await others(env);
    await embedding(env);

    // R5: the title of the window is the app's. The page's own does change.
    await probe("win-title", async () => {
      document.title = "CC Viewer";
      const call = window.mygo ? await outcome(window.mygo.window.setTitle("CC Viewer")) : "none";
      await pause(1000);
      return `document=${document.title} setTitle=${call}`;
    });

    await downloads();

    // Links. Each is asked about, and cancelled, so the next one waits for the
    // pause of that Cancel to end. That the page is still here to report shows
    // that it did not leave.
    const wait = () => pause(3500);
    // P19: a plain link, which would take the window itself.
    await probe("win-P19", async () => {
      follow(PLAIN);
      await pause(1000);
      return "stayed";
    });
    await wait();
    await probe("win-blank", async () => {
      follow(`https://example.invalid/blank?from=${ID}`, "_blank");
      await pause(1000);
      return "clicked";
    });
    await wait();
    await probe("win-P15", async () => {
      const answer = (opened) => (opened === null ? "null" : "opened");
      const first = answer(window.open(EXTERNAL));
      await pause(500);
      const second = answer(window.open(EXTERNAL));
      await pause(500);
      return `first=${first} second=${second}`;
    });
    await wait();
    await probe("win-mailto", async () => {
      follow("mailto:probe@example.invalid");
      await pause(1000);
      return "stayed";
    });
    await wait();
    await probe("win-assign", async () => {
      location.assign(`https://example.invalid/assign?from=${ID}`);
      await pause(1000);
      return "stayed";
    });
    // Nowhere else but its own artifact, and nothing is asked about these.
    await probe("win-refused", async () => {
      const targets = [
        `${env.otherOrigin}/a/${env.other}/index.md?from=${ID}-win-nav`,
        `${ORIGIN}/a/${env.other}/index.md?from=${ID}-win-nav-own-host`,
        "mygo://localhost/",
        env.fileEvil,
        "about:blank",
        "data:text/html,left",
        URL.createObjectURL(new Blob(["left"], { type: "text/html" })),
      ];
      let tried = 0;
      for (const target of targets) {
        try {
          location.assign(target);
        } catch (error) {
          // Refused with an error: still refused.
        }
        tried++;
        await pause(700);
      }
      return `stayed tried=${tried}`;
    });
    // The control: it does go to a file of its own artifact, and ends there.
    location.assign(`${BASE}landed.html?win`);
  };

  const main = async () => {
    addEventListener("error", (event) => report("script-error", String(event.message)));
    const query = new URLSearchParams(location.search);

    // P18 (d), the residual of R12: the test loads this page once more with the
    // real host of the second artifact, as if it had leaked, and the files
    // load. Then nothing else runs.
    const leaked = query.get("ccv-other-host");
    const env = await (await get(BASE + "env.json")).json();
    if (leaked) {
      await probe("P18-leaked", () => embed(`artifact://${leaked}/a/${env.other}/`, "other", `${ID}-leaked`));
      return;
    }
    // P19, the viewer half: a plain link in the frame.
    if (query.get("ccv-mode") === "link") {
      await probe("P19", async () => {
        follow(PLAIN);
        await pause(1000);
        return "stayed";
      });
      return;
    }
    await (windowed ? inWindow(env) : inFrame(env));
  };
  main().catch((error) => {
    report("fatal", String(error));
  });
};
