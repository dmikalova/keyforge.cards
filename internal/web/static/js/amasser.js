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
    $("amasser-sync").disabled = running;
    $("amasser-cancel").hidden = !running;
  };

  const renderAccounts = (accounts) => {
    const list = $("amasser-accounts");
    const rows = accounts
      .filter((a) => a.site !== "kfc")
      .map((a) => {
        const status = a.signedOut
          ? el("a", {
              href: signIn[a.site],
              target: "_blank",
              rel: "noopener",
              textContent: "Sign in again",
            })
          : el("span", { textContent: "Signed in" });
        const remove = el("button", { type: "button", className: "link", textContent: "Remove" });
        remove.addEventListener("click", () =>
          change({ type: "REMOVE_ACCOUNT", site: a.site, id: a.id }),
        );
        return el(
          "li",
          {},
          el("span", { className: "site" }, siteName(a.site)),
          el("span", { className: "user", textContent: a.username || a.id }),
          status,
          remove,
        );
      });
    list.replaceChildren(...(rows.length ? rows : [el("li", { textContent: "No accounts yet." })]));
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

  const renderMapping = (st) => {
    const mv = st.accounts.filter((a) => a.site === "mv");
    const outs = st.accounts.filter((a) => targets.includes(a.site));
    const box = $("amasser-mapping");
    $("amasser-mapping-section").hidden = mv.length < 2 || outs.length === 0;
    box.replaceChildren(
      ...outs.map((t) => {
        const key = `${t.site}:${t.id}`;
        const picked = st.settings.mapping[key];
        const boxes = mv.map((m) => {
          const input = el("input", {
            type: "checkbox",
            checked: !picked || picked.includes(m.id),
          });
          input.dataset.target = key;
          input.dataset.mv = m.id;
          return el("label", { className: "check" }, input, ` ${m.username || m.id}`);
        });
        return el(
          "fieldset",
          {},
          el("legend", {}, siteName(t.site), `: ${t.username || t.id}`),
          ...boxes,
        );
      }),
    );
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
