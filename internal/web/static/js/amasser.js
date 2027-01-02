// The Amasser page and its settings page talk to the Amasser extension
// through the bridge of its content script. The bridge marks the page with
// data-amasser and passes window messages to the extension. The answers
// have no tokens: the tokens stay in the extension.
(() => {
  "use strict";

  const names = {
    mv: "Master Vault",
    dok: "Decks of KeyForge",
    tco: "The Crucible Online",
    kfc: "KF Cards",
  };
  const signIn = {
    mv: "https://www.keyforgegame.com/my-decks",
    dok: "https://decksofkeyforge.com/my-decks",
    tco: "https://thecrucible.online/decks",
  };
  const targets = ["dok", "tco", "kfc"];

  // found resolves to the version of the extension, or "" without it.
  const found = new Promise((resolve) => {
    const mark = () => document.documentElement.dataset.amasser || "";
    if (mark()) {
      resolve(mark());
      return;
    }
    const hello = (e) => {
      if (
        e.source === window &&
        e.data &&
        e.data.source === "amasser-ext" &&
        e.data.type === "HELLO"
      ) {
        removeEventListener("message", hello);
        resolve(String(e.data.version || "?"));
      }
    };
    addEventListener("message", hello);
    setTimeout(() => {
      removeEventListener("message", hello);
      resolve(mark());
    }, 1500);
  });

  let seq = 0;

  // ask sends a request to the extension and resolves to its answer.
  const ask = (request) =>
    new Promise((resolve, reject) => {
      seq += 1;
      const id = `${Date.now()}-${seq}`;
      const done = () => {
        removeEventListener("message", answer);
        clearTimeout(timer);
      };
      const answer = (e) => {
        const d = e.data;
        if (
          e.source !== window ||
          e.origin !== location.origin ||
          !d ||
          d.source !== "amasser-ext" ||
          d.id !== id
        ) {
          return;
        }
        done();
        // A string is an error of the extension. The import answers {ok: false, error: {line, message}}
        // for a bad file: that is an answer, for the page to show.
        if (d.result && typeof d.result.error === "string" && d.result.error) {
          reject(new Error(d.result.error));
        } else {
          resolve(d.result);
        }
      };
      const timer = setTimeout(() => {
        done();
        reject(new Error("The extension did not answer."));
      }, 30000);
      addEventListener("message", answer);
      postMessage({ source: "amasser-page", id, request }, location.origin);
    });

  // Only Amasser 2 has the sync and settings page. The store still ships
  // 1.x, which also marks the page.
  const hasSync = found.then((v) => Number(v.split(".")[0]) >= 2);

  // capabilities resolves to the features of the extension (Amasser 2.5 and
  // later). The options of a feature show only when it is there, so an old
  // extension never shows an option that it cannot use.
  const capabilities = found.then(
    (v) =>
      new Promise((resolve) => {
        const read = () =>
          (document.documentElement.dataset.amasserCapabilities || "").split(" ").filter(Boolean);
        if (!v || read().length || Number(v.split(".")[0]) < 2) {
          resolve(v ? read() : []);
          return;
        }
        const hello = (e) => {
          if (e.source === window && e.data && e.data.type === "HELLO" && e.data.capabilities) {
            removeEventListener("message", hello);
            resolve(e.data.capabilities.map(String));
          }
        };
        addEventListener("message", hello);
        setTimeout(() => {
          removeEventListener("message", hello);
          resolve(read());
        }, 1500);
      }),
  );

  // The scan page and the clone list use the bridge too (scan.js).
  globalThis.amasserBridge = { found, ask, capabilities };

  const link = document.getElementById("amasser-settings-link");
  if (link) {
    hasSync.then((ok) => {
      link.hidden = !ok;
    });
  }

  // A page cannot see an extension that is off. Chrome turns Amasser off
  // after an update that asks for more site access, and Firefox holds the
  // update until the person allows it. So when this browser had Amasser
  // before, or the sync page sent the browser here, say how to turn it on.
  const seenKey = "amasser-seen";
  const off = document.getElementById("amasser-off");
  found.then((v) => {
    if (v) {
      try {
        localStorage.setItem(seenKey, v);
      } catch {
        // Storage can be off. The hint is only a help.
      }
    }
    if (!off) {
      return;
    }
    let seen = "";
    try {
      seen = localStorage.getItem(seenKey) || "";
    } catch {
      seen = "";
    }
    const fromSync = new URLSearchParams(location.search).has("from");
    if (v && Number(v.split(".")[0]) < 2) {
      off.textContent =
        `This browser has Amasser ${v}. The sync page needs Amasser 2. The browser ` +
        "updates extensions on its own within a day, and it can ask you to allow the " +
        "new site access of the update.";
      off.hidden = false;
      return;
    }
    if (v || !(seen || fromSync)) {
      return;
    }
    off.replaceChildren();
    if (/Firefox\//.test(navigator.userAgent)) {
      off.textContent =
        "Is Amasser installed, but this page cannot find it? After an update that asks " +
        "for more access, Firefox waits for your OK. Open the Firefox menu, accept the " +
        "Amasser update, then reload this page. If Amasser is off, turn it on in about:addons.";
    } else {
      const address = "chrome://extensions/?id=nmlpikoganplgciecgaboddhndemaohl";
      const code = document.createElement("code");
      code.textContent = address;
      const copy = document.createElement("button");
      copy.type = "button";
      copy.className = "button small secondary";
      copy.textContent = "Copy";
      copy.addEventListener("click", () => {
        navigator.clipboard.writeText(address).then(
          () => {
            copy.textContent = "Copied";
            setTimeout(() => {
              copy.textContent = "Copy";
            }, 2000);
          },
          () => {
            copy.textContent = "Copy failed";
          },
        );
      });
      off.append(
        "Is Amasser installed, but this page cannot find it? After an update that asks " +
          "for more site access, Chrome turns Amasser off until you allow it. Open the " +
          "Extensions menu (the puzzle piece), or paste this address in a new tab: ",
        code,
        " ",
        copy,
        ". Turn on KeyForge Amasser, then reload this page.",
      );
    }
    off.hidden = false;
  });

  const form = document.getElementById("amasser-form");
  if (!form) {
    return;
  }

  // The scan part of the page has its own URL: the old link /sync#scan-app
  // comes to it, and keeps the refile query.
  if (location.hash === "#scan-app") {
    location.replace(
      "/scan" + (new URLSearchParams(location.search).has("refile") ? "?refile=1" : ""),
    );
    return;
  }

  const $ = (id) => document.getElementById(id);
  let state = null;
  let poll = 0;

  const el = (tag, props, ...kids) => {
    const n = document.createElement(tag);
    Object.assign(n, props);
    n.append(...kids);
    return n;
  };

  // showError shows an error in a toast (mklv-ui), and closes the last
  // one. A null error only closes it.
  let closeError = () => {};
  const showError = (err) => {
    closeError();
    closeError = () => {};
    if (!err) {
      return;
    }
    const message = err instanceof Node ? err : String(err.message || err);
    if (globalThis.mklvUI && globalThis.mklvUI.toast) {
      closeError = globalThis.mklvUI.toast(message, { kind: "error" });
    } else {
      console.error(message);
    }
  };

  const when = (ms) => (ms ? new Date(ms).toLocaleString() : "never");

  // The sync line says when the last sync ended. While a sync runs, the
  // button says so and the account cards show which account it works on.
  const renderStatus = (s) => {
    const running = s.state === "running";
    $("amasser-status").textContent = running ? "" : `Last sync: ${when(s.finished)}`;
    $("amasser-status").hidden = running;
    document.documentElement.classList.toggle("amasser-syncing", running);
    const button = $("amasser-sync");
    button.disabled = running;
    button.classList.toggle("busy", running);
    button.querySelector(".label").textContent = running ? "Syncing" : "Sync now";
    $("amasser-cancel").hidden = !running;
  };

  // order is the order of the sites in the account list.
  const order = ["mv", "kfc", "dok", "tco"];

  // accountButton is a small button of a row of the account table.
  const accountButton = (text, secondary, onClick) => {
    const b = el("button", {
      type: "button",
      className: secondary ? "button small secondary" : "button small",
      textContent: text,
    });
    b.addEventListener("click", onClick);
    return b;
  };

  // signInAgain opens the site of an account in a new tab, or connects
  // keyforge.cards again.
  const signInAgain = (a) =>
    a.site === "kfc" ? connectKfc() : window.open(signIn[a.site], "_blank", "noopener");

  // The sites that need the access of the person (the extension asks for it
  // when it is installed). keyforge.cards is the account of the person.
  const optional = ["mv", "dok", "tco"];
  const denied = (site) =>
    optional.includes(site) && Boolean(state && state.access) && state.access[site] !== true;

  // count is the deck line of an account card: the decks read from a
  // Master Vault account, or the decks that a target account has of the
  // decks that it gets.
  const count = (a) => {
    if (a.synced === undefined) {
      return "";
    }
    if (a.expected === undefined) {
      return `${a.synced.toLocaleString()} decks`;
    }
    return `${a.synced.toLocaleString()} / ${a.expected.toLocaleString()} decks synced`;
  };

  // renderAccounts draws one list, with one card for each account: the
  // switch, the site and the user name, the buttons, and a line with the
  // state, the deck counts and a spinner while the sync works on the account.
  // A site without an account has one card of its own, and the access of a
  // site (Allow) is on the cards of that site. keyforge.cards is a card too.
  const renderAccounts = (accounts) => {
    const status = state ? state.status : {};
    const cards = [];
    for (const site of order) {
      const mine = accounts.filter((a) => a.site === site);
      if (mine.length === 0 && !unused(site)) {
        cards.push(emptyCard(site));
      }
      for (const a of mine) {
        cards.push(accountCard(a, status));
      }
    }
    $("amasser-accounts").replaceChildren(...cards);
  };

  const connectKfc = () => {
    ask({ type: "CONNECT_KFC" }).then(
      (st) => {
        showError(null);
        render(st);
      },
      (err) => {
        if (err.message === "signed_out") {
          const back = encodeURIComponent(location.href);
          showError(
            el(
              "span",
              {},
              "Sign in to KF Cards first: ",
              el("a", {
                href: `https://login.keyforge.cards/?return=${back}`,
                textContent: "sign in",
              }),
              ".",
            ),
          );
          return;
        }
        showError(err);
      },
    );
  };

  const allow = (site) =>
    accountButton("Allow", false, () => ask({ type: "ALLOW_SITE", site }).catch(showError));

  // unused is true for a DoK or TCO that no sync uses: it has no card, and
  // it gets one when the person picks it as a target. An extension without
  // needsSignIn (before 2.5) lists each site.
  const unused = (site) =>
    (site === "dok" || site === "tco") &&
    Boolean(state) &&
    Array.isArray(state.needsSignIn) &&
    !state.needsSignIn.includes(site);

  // emptyCard is the card of a site without an account.
  const emptyCard = (site) => {
    const head = el(
      "div",
      { className: "head" },
      el("span", { className: "site" }, siteName(site)),
    );
    const actions = el("span", { className: "actions" });
    let text = "";
    if (site === "kfc") {
      text = "Not connected";
      actions.append(accountButton("Connect", false, connectKfc));
    } else if (denied(site)) {
      text = "Not allowed";
      actions.append(allow(site));
    } else {
      text = `Not signed in. Sign in on ${names[site]} in this browser; Amasser then picks it up.`;
      actions.append(
        accountButton("Sign in", false, () => window.open(signIn[site], "_blank", "noopener")),
      );
    }
    head.append(actions);
    const card = el(
      "li",
      { className: "account" },
      head,
      el("div", { className: "line" }, el("span", { className: "count", textContent: text })),
    );
    card.dataset.site = site;
    return card;
  };

  const accountCard = (a, status) => {
    const key = `${a.site}:${a.id}`;
    const head = el("div", { className: "head" });
    if (targets.includes(a.site)) {
      const box = el("input", {
        type: "checkbox",
        className: "on",
        checked: !(state && (state.settings.off || []).includes(key)),
      });
      box.dataset.off = key;
      box.setAttribute("aria-label", `Sync ${names[a.site]} ${a.username || a.id}`);
      head.append(box);
    }
    head.append(
      el("span", { className: "site" }, siteName(a.site)),
      el("span", { className: "user", textContent: a.username || a.id }),
    );
    const actions = el("span", { className: "actions" });
    const noAccess = denied(a.site);
    if (noAccess) {
      actions.append(allow(a.site));
    } else if (a.signedOut) {
      actions.append(accountButton("Sign in again", false, () => signInAgain(a)));
    } else {
      const resync = accountButton("Resync", true, () =>
        ask({ type: "SYNC_ACCOUNT", site: a.site, id: a.id }).then(refresh, showError),
      );
      resync.disabled = status.state === "running";
      resync.title =
        a.site === "mv" ? "Read all the decks again" : "Read the decks on the site again";
      actions.append(resync);
    }
    actions.append(
      accountButton("Remove", true, () =>
        a.site === "kfc"
          ? disconnectKfc(a)
          : change({ type: "REMOVE_ACCOUNT", site: a.site, id: a.id }),
      ),
    );
    head.append(actions);
    const busy = status.state === "running" && status.account === key;
    const line = el(
      "div",
      { className: "line" },
      el("span", { className: busy ? "spinner" : "spinner off", ariaHidden: "true" }),
      el("span", {
        className: "count",
        textContent: [
          noAccess ? "Not allowed" : "",
          a.signedOut ? "Signed out" : "",
          busy ? "Syncing" : "",
          count(a),
        ]
          .filter(Boolean)
          .join(" · "),
      }),
    );
    const card = el("li", { className: busy ? "account busy" : "account" }, head, line);
    card.dataset.account = key;
    return card;
  };

  // The card of the account says which account goes.
  const disconnectKfc = (a) => change({ type: "REMOVE_ACCOUNT", site: "kfc", id: a.id });

  // siteName is the name of a site with its icon, as on the page (site in
  // pages.templ). The icons are on the account list.
  const siteName = (key) => {
    const src = $("amasser-accounts").dataset[`icon${key[0].toUpperCase()}${key.slice(1)}`];
    const mark = src
      ? el("img", { className: "site-mark", src, width: 20, height: 20, alt: "" })
      : "";
    return el("span", { className: "site-name" }, mark, names[key]);
  };

  // renderMapping draws the grid of the accounts: a row for each Master
  // Vault account and a column for each target account. A ticked cell sends
  // the decks of the row to the column.
  const renderMapping = (st) => {
    const mv = st.accounts.filter((a) => a.site === "mv");
    const outs = st.accounts
      .filter((a) => targets.includes(a.site))
      .sort((a, b) => order.indexOf(a.site) - order.indexOf(b.site));
    $("amasser-mapping-section").hidden = mv.length < 2 || outs.length === 0;
    const head = el(
      "tr",
      {},
      el("th", { scope: "col" }, siteName("mv")),
      ...outs.map((t) =>
        el("th", { scope: "col" }, siteName(t.site), el("br"), t.username || t.id),
      ),
    );
    const rows = mv.map((m) =>
      el(
        "tr",
        {},
        el("th", { scope: "row", textContent: m.username || m.id }),
        ...outs.map((t) => {
          const key = `${t.site}:${t.id}`;
          const picked = st.settings.mapping[key];
          const input = el("input", {
            type: "checkbox",
            checked: !picked || picked.includes(m.id),
          });
          input.setAttribute(
            "aria-label",
            `${names[t.site]} ${t.username || t.id} gets the decks of ${m.username || m.id}`,
          );
          input.dataset.target = key;
          input.dataset.mv = m.id;
          return el("td", {}, input);
        }),
      ),
    );
    $("amasser-mapping").replaceChildren(
      el("table", {}, el("thead", {}, head), el("tbody", {}, ...rows)),
    );
  };

  // levelOf reads the level of a line. A line from before the levels has
  // only the error flag.
  const levelOf = (e) => e.level || (e.error ? "error" : "info");

  // shown applies the filters of the log: errors and warnings only, and one site.
  const shown = (e) => {
    if ($("amasser-log-problems").checked && levelOf(e) === "info") {
      return false;
    }
    const site = $("amasser-log-site").value;
    return site === "" || e.site === site;
  };

  const clock = (at) => new Date(at).toISOString().replace("T", " ").slice(0, 19);

  // logLine is one line: the time, the level, the text, and the deck and the
  // kind of error when the text does not hold them.
  const logLine = (e) => {
    const level = levelOf(e);
    const extra = [
      e.deck && !e.text.includes(e.deck) ? `deck ${e.deck}` : "",
      e.kind && level !== "info" ? `[${e.kind}]` : "",
    ].filter(Boolean);
    return [clock(e.at).slice(11), level.toUpperCase().padEnd(5), e.text, ...extra].join(" ");
  };

  // logText is the log as text: one block for each sync, the newest sync
  // first, and the lines of a sync in the order they happened. The
  // extension takes the credentials out before it keeps a line.
  const logText = (log) => {
    const groups = [];
    for (const e of log.toReversed()) {
      const run = e.run || 0;
      const last = groups.at(-1);
      if (last && last.run === run) {
        last.lines.push(e);
      } else {
        groups.push({ run, lines: [e] });
      }
    }
    return groups
      .reverse()
      .map((g) => ({ ...g, lines: g.lines.filter(shown) }))
      .filter((g) => g.lines.length > 0)
      .map((g) => {
        const head = g.run ? `── Sync ${clock(g.run)} UTC ──` : "── Between syncs ──";
        return [head, ...g.lines.map(logLine)].join("\n");
      })
      .join("\n\n");
  };

  // renderLog shows the log and its count of errors. It leaves the text as
  // it is when nothing changed, so a reader keeps the scroll place.
  const plural = (n, noun) => `${n} ${noun}${n === 1 ? "" : "s"}`;

  const renderLog = (log) => {
    const entries = log || [];
    const errors = entries.filter((e) => levelOf(e) === "error").length;
    $("amasser-h-errors").textContent =
      `Sync log (${plural(entries.length, "line")}` +
      (errors ? `, ${plural(errors, "error")})` : ")");
    const text = entries.length
      ? logText(entries) || "No line matches the filters."
      : "Nothing yet. Start a sync.";
    if ($("amasser-log").textContent !== text) {
      $("amasser-log").textContent = text;
    }
  };

  // renderReports shows the error reports only to an Amasser that has
  // them, with the Firefox consent hint and the last report. An older
  // Amasser drops the setting, so its switch would turn itself off.
  const renderReports = (st) => {
    $("amasser-reports").hidden = !("reports" in st.settings);
    $("amasser-reports-firefox").hidden = !(st.settings.reports && st.reportsAllowed === false);
    const last = st.lastReport;
    $("amasser-last-report-box").hidden = !last;
    $("amasser-last-report").textContent = last ? JSON.stringify(last, null, 2) : "";
  };

  // The Scan decks section has inputs with names that are not settings.
  // The Master Vault record options are in the form only while the extension has them.
  const fields = () =>
    [...form.querySelectorAll("input[name]")].filter(
      (i) =>
        !i.closest("#scan-app") &&
        !(i.closest("#amasser-record") && !(state && state.settings.record)),
    );

  const read = (o, path) => path.split(".").reduce((v, k) => (v ? v[k] : undefined), o);

  // The DoK options that DoK can refuse (they need a Patreon tier), by input name.
  const dokOptions = { "notes.sync": "notes", "notes.tags": "tags" };

  // markRefused grays out an option that DoK refused, with a warning sign
  // next to it, and undoes that when DoK lets the account use it again.
  const markRefused = (input, refused) => {
    const label = input.closest("label");
    // A box that is still ticked stays usable, so the person can untick it.
    input.disabled = refused && !input.checked;
    if (!label) {
      return;
    }
    label.classList.toggle("unavailable", refused);
    const mark = label.querySelector(".warn-mark");
    if (!refused) {
      mark?.remove();
    } else if (!mark) {
      label.append(
        el("span", {
          className: "warn-mark",
          textContent: "\u26A0",
          title:
            "Decks of KeyForge did not allow this for your account. It may need a Patreon tier on Decks of KeyForge.",
          role: "img",
          ariaLabel: "Not available on your Decks of KeyForge account",
        }),
      );
    }
  };

  // The record section shows for an extension that has the capability and the setting.
  let recordCap = false;
  capabilities.then((c) => {
    recordCap = c.includes("mv-record-settings");
    if (state) {
      $("amasser-record").hidden = !(recordCap && state.settings.record);
    }
  });

  const renderSettings = (s, features) => {
    $("amasser-record").hidden = !(recordCap && s.record);
    for (const input of fields()) {
      const v = read(s, input.name);
      if (input.type === "radio") {
        input.checked = v === input.value;
      } else {
        input.checked = v === true;
      }
      const option = dokOptions[input.name];
      if (option) {
        markRefused(input, Boolean(features) && features[option] === false);
      }
    }
  };

  // minVersion is the oldest extension that has all that this page uses.
  // An older one still works; the page asks for the update.
  const minVersion = "2.3.0";

  const older = (a, b) => {
    const pa = a.split(".").map(Number);
    const pb = b.split(".").map(Number);
    for (let i = 0; i < 3; i++) {
      if ((pa[i] || 0) !== (pb[i] || 0)) {
        return (pa[i] || 0) < (pb[i] || 0);
      }
    }
    return false;
  };

  // checkVersion shows a notice when the extension is older than the page,
  // or when a local build is behind main of the Amasser repository. It
  // never blocks the page.
  let checked = false;
  const checkVersion = (st) => {
    if (checked) {
      return;
    }
    checked = true;
    const notice = $("amasser-update");
    const show = (text) => {
      notice.textContent = text;
      notice.hidden = false;
    };
    if (older(st.version || "0", minVersion)) {
      show(
        `This page works best with Amasser ${minVersion} or newer, and this browser has ` +
          `${st.version}. The browser updates extensions on its own within a day.`,
      );
      return;
    }
    if (!st.build) {
      return;
    }
    const commit = st.build.replace(/-dirty$/, "");
    fetch("https://api.github.com/repos/dmikalova/keyforge-amasser/commits/main", {
      headers: { Accept: "application/vnd.github+json" },
    })
      .then((r) => (r.ok ? r.json() : null))
      .then((c) => {
        if (c && typeof c.sha === "string" && !c.sha.startsWith(commit)) {
          show(
            `This local Amasser build (${commit.slice(0, 7)}) is not main ` +
              `(${c.sha.slice(0, 7)}). Pull, run node scripts/build.ts, and reload the extension.`,
          );
        }
      })
      .catch(() => {});
  };

  // The last state that the page drew: the same state draws nothing, so a poll
  // does not take the focus or flip a box that the person is changing.
  let drawn = "";
  // The polls of a connect that waits (the state says "connecting"). The
  // extension keeps that mark after a Cancel until the next sync, so these
  // polls stop after a cap. A sync that runs is polled for as long as it runs.
  let connectPolls = 0;
  const connectCap = () => Number(globalThis.amasserPollCap) || 20;

  const render = (st) => {
    state = st;
    const json = JSON.stringify(st);
    schedule(st);
    if (json === drawn) {
      return;
    }
    drawn = json;
    checkVersion(st);
    renderStatus(st.status);
    renderAccounts(st.accounts);
    renderSettings(st.settings, st.dokFeatures);
    renderMapping(st);
    renderLog(st.log);
    renderReports(st);
  };

  // schedule sets the next poll. A hidden tab does not poll: it looks again
  // when the tab shows. An old extension has no "connecting".
  const schedule = (st) => {
    clearTimeout(poll);
    let again = false;
    if (st.status.state === "running") {
      connectPolls = 0;
      again = true;
    } else if (st.connecting === true && connectPolls < connectCap()) {
      connectPolls++;
      again = true;
    }
    if (again && !document.hidden) {
      poll = setTimeout(refresh, 2000);
    }
  };

  const refresh = () => ask({ type: "GET_STATE" }).then(render, showError);

  const change = (request) => {
    connectPolls = 0;
    return changeNow(request);
  };

  const changeNow = (request) =>
    ask(request).then((st) => {
      showError(null);
      if (st && st.settings) {
        render(st);
      } else {
        return refresh();
      }
    }, showError);

  // collect returns the settings of the form, on top of the last state.
  const collect = () => {
    const s = structuredClone(state.settings);
    for (const input of fields()) {
      const [group, key] = input.name.split(".");
      if (input.type === "radio") {
        if (input.checked) {
          s[group][key] = input.value;
        }
      } else if (key) {
        s[group][key] = input.checked;
      } else {
        s[group] = input.checked;
      }
    }
    const mapping = {};
    for (const input of $("amasser-mapping").querySelectorAll("input[data-target]")) {
      (mapping[input.dataset.target] ||= []).push(...(input.checked ? [input.dataset.mv] : []));
    }
    // An account that the extension hides (its site is unused) has no input,
    // and keeps its entries.
    const shown = new Set(state.accounts.map((a) => `${a.site}:${a.id}`));
    s.off = [
      ...(state.settings.off || []).filter((key) => !shown.has(key)),
      ...[...$("amasser-accounts").querySelectorAll("input[data-off]")]
        .filter((input) => !input.checked)
        .map((input) => input.dataset.off),
    ];
    const mvCount = state.accounts.filter((a) => a.site === "mv").length;
    s.mapping = {
      ...Object.fromEntries(
        Object.entries(state.settings.mapping || {}).filter(([key]) => !shown.has(key)),
      ),
      ...Object.fromEntries(Object.entries(mapping).filter(([, ids]) => ids.length < mvCount)),
    };
    return s;
  };

  form.addEventListener("change", () => {
    if (state) {
      change({ type: "SET_SETTINGS", settings: collect() });
    }
  });
  form.addEventListener("submit", (e) => e.preventDefault());

  $("amasser-sync").addEventListener("click", () => {
    ask({ type: "SYNC_START", reason: "button" }).then(refresh, showError);
  });
  // The reset asks first, in a dialog of mklv-ui.
  $("amasser-reset").addEventListener("click", () => {
    if (!(globalThis.mklvUI && globalThis.mklvUI.open("amasser-reset-dialog"))) {
      $("amasser-reset-dialog").showModal();
    }
  });
  $("amasser-reset-yes").addEventListener("click", () => {
    $("amasser-reset-dialog").close();
    change({ type: "RESET" });
  });
  $("amasser-cancel").addEventListener("click", () => {
    ask({ type: "SYNC_CANCEL" }).then(refresh, showError);
  });
  $("amasser-copy-log").addEventListener("click", (e) => {
    const button = e.currentTarget;
    navigator.clipboard.writeText(logText((state && state.log) || [])).then(() => {
      button.textContent = "Copied";
      setTimeout(() => {
        button.textContent = "Copy";
      }, 2000);
    }, showError);
  });
  // The filters change only the view, not the settings: stop the change at
  // the filter so the form does not save.
  for (const id of ["amasser-log-problems", "amasser-log-site"]) {
    $(id).addEventListener("change", (e) => {
      e.stopPropagation();
      renderLog((state && state.log) || []);
    });
  }
  $("amasser-clear-log").addEventListener("click", () => {
    change({ type: "CLEAR_LOG" });
  });
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && state) {
      connectPolls = 0;
      refresh();
    }
  });

  // The account page and the options link of Amasser 1 open this page.
  // Without Amasser 2, the Amasser page has the store links.
  hasSync.then((ok) => {
    if (!ok) {
      location.replace("/?from=sync");
      return;
    }
    refresh().then(() => {
      if (state) {
        $("amasser-missing").hidden = true;
        form.hidden = false;
      }
    });
  });
})();
