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
    kfc: "keyforge.cards",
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
        if (d.result && d.result.error) {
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

  const link = document.getElementById("amasser-settings-link");
  if (link) {
    found.then((v) => {
      link.hidden = !v;
    });
  }

  const form = document.getElementById("amasser-form");
  if (!form) {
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

  const renderStatus = (s) => {
    const running = s.state === "running";
    const parts = [
      running ? `Syncing: ${s.stage || "starting"}` : `Last sync: ${when(s.finished)}`,
    ];
    if (s.decks) {
      parts.push(`${s.decks.toLocaleString()} Master Vault decks`);
    }
    if (!running && s.error) {
      parts.push(`Problem: ${s.error}`);
    }
    $("amasser-status").textContent = parts.join(" · ");
    document.documentElement.classList.toggle("amasser-syncing", running);
    $("amasser-sync").disabled = running;
    $("amasser-cancel").hidden = !running;
  };

  // order is the order of the sites in the account table.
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
    a.site === "kfc"
      ? $("amasser-connect").click()
      : window.open(signIn[a.site], "_blank", "noopener");

  const renderAccounts = (accounts) => {
    const body = $("amasser-accounts").tBodies[0];
    const rows = accounts
      .filter((a) => order.includes(a.site))
      .sort((a, b) => order.indexOf(a.site) - order.indexOf(b.site))
      .map((a) => {
        const on = el("td", { className: "on" });
        if (targets.includes(a.site)) {
          const box = el("input", {
            type: "checkbox",
            checked: !(state && (state.settings.off || []).includes(`${a.site}:${a.id}`)),
          });
          box.dataset.off = `${a.site}:${a.id}`;
          box.setAttribute("aria-label", `Sync ${names[a.site]} ${a.username || a.id}`);
          on.append(box);
        }
        const actions = el("td", { className: "actions" });
        if (a.signedOut) {
          actions.append(accountButton("Sign in again", false, () => signInAgain(a)));
        }
        actions.append(
          accountButton("Remove", true, () =>
            a.site === "kfc"
              ? $("amasser-disconnect").click()
              : change({ type: "REMOVE_ACCOUNT", site: a.site, id: a.id }),
          ),
        );
        return el(
          "tr",
          {},
          on,
          el("td", { className: "site" }, siteName(a.site)),
          el("td", {
            className: "user",
            textContent: a.username || a.id,
          }),
          el("td", {
            className: "count",
            textContent: a.synced === undefined ? "" : `${a.synced.toLocaleString()} decks`,
          }),
          actions,
        );
      });
    if (rows.length === 0) {
      rows.push(el("tr", {}, el("td", { colSpan: 5, textContent: "No accounts yet." })));
    }
    body.replaceChildren(...rows);
  };

  // siteName is the name of a site with its icon, as on the page (site in
  // pages.templ). The icons are on the account list.
  const siteName = (key) => {
    const src = $("amasser-accounts").dataset[`icon${key[0].toUpperCase()}${key.slice(1)}`];
    const mark = src
      ? el("img", { className: "site-mark", src, width: 20, height: 20, alt: "" })
      : "";
    return el("span", { className: "site-name" }, mark, names[key]);
  };

  const renderKfc = (accounts) => {
    const k = accounts.find((a) => a.site === "kfc");
    let text = "Not connected.";
    if (k) {
      text = k.signedOut
        ? `The connection of ${k.username} ended. Connect again.`
        : `Connected as ${k.username}.`;
    }
    $("amasser-kfc").textContent = text;
    $("amasser-connect").textContent = k ? "Connect again" : "Connect";
    $("amasser-connect").hidden = Boolean(k && !k.signedOut);
    $("amasser-disconnect").hidden = !k;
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

  // logText is the error log as plain text, one error a line, the newest
  // first. The extension hides the tokens before it keeps an error.
  const logText = (log) => log.map((e) => `${new Date(e.at).toISOString()} ${e.text}`).join("\n");

  const renderLog = (log) => {
    const entries = log || [];
    $("amasser-errors").hidden = entries.length === 0;
    $("amasser-h-errors").textContent = `Errors (${entries.length})`;
    $("amasser-log").textContent = logText(entries);
  };

  const fields = () => form.querySelectorAll("input[name]");

  const read = (o, path) => path.split(".").reduce((v, k) => (v ? v[k] : undefined), o);

  const renderSettings = (s) => {
    for (const input of fields()) {
      const v = read(s, input.name);
      if (input.type === "radio") {
        input.checked = v === input.value;
      } else {
        input.checked = v === true;
      }
    }
  };

  const render = (st) => {
    state = st;
    renderStatus(st.status);
    renderAccounts(st.accounts);
    renderKfc(st.accounts);
    renderSettings(st.settings);
    renderMapping(st);
    renderLog(st.log);
    clearTimeout(poll);
    if (st.status.state === "running") {
      poll = setTimeout(refresh, 2000);
    }
  };

  const refresh = () => ask({ type: "GET_STATE" }).then(render, showError);

  const change = (request) =>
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
    s.off = [...$("amasser-accounts").querySelectorAll("input[data-off]")]
      .filter((input) => !input.checked)
      .map((input) => input.dataset.off);
    const mvCount = state.accounts.filter((a) => a.site === "mv").length;
    s.mapping = Object.fromEntries(
      Object.entries(mapping).filter(([, ids]) => ids.length < mvCount),
    );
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
  $("amasser-clear-log").addEventListener("click", () => {
    change({ type: "CLEAR_LOG" });
  });
  $("amasser-connect").addEventListener("click", () => {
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
              "Sign in to keyforge.cards first: ",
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
  });
  $("amasser-disconnect").addEventListener("click", () => {
    const k = state && state.accounts.find((a) => a.site === "kfc");
    if (k) {
      change({ type: "REMOVE_ACCOUNT", site: "kfc", id: k.id });
    }
  });

  document.addEventListener("visibilitychange", () => {
    if (!document.hidden && state) {
      refresh();
    }
  });

  found.then((v) => {
    if (!v) {
      $("amasser-looking").hidden = true;
      $("amasser-install").hidden = false;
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
