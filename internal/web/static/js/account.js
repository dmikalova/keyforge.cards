// The account page of keyforge.cards. It asks login who the reader is and
// each site for its settings, with the cookie of the account, and fills the
// sections. A 401 gets one refresh of the sign-in, then a second try.
(() => {
  "use strict";

  const main = document.querySelector("main.account");
  if (!main) return;

  const { login, decks, back, hint } = main.dataset;
  const $ = (id) => document.getElementById(id);
  const status = $("account-status");

  const say = (text) => {
    status.textContent = text;
    status.hidden = text === "";
  };

  // The notices and errors that login sends back in the query, after a
  // link or a step-up sign-in. The page shows only these fixed texts.
  const notices = {
    linked: "The sign-in method is added.",
    taken:
      "That sign-in method or email belongs to another account. Sign in with it and delete that account first, or keep both.",
  };

  const call = async (url, init = {}) => {
    const go = () =>
      fetch(url, {
        credentials: "include",
        ...init,
        headers: { Accept: "application/json", ...(init.headers || {}) },
      });
    let r = await go();
    if (r.status === 401) {
      const again = await fetch(login + "/refresh", { method: "POST", credentials: "include" });
      if (again.ok) r = await go();
    }
    return r;
  };

  const json = (body) => ({
    body: JSON.stringify(body),
    headers: { "Content-Type": "application/json" },
  });

  const el = (tag, props = {}, ...kids) => {
    const n = Object.assign(document.createElement(tag), props);
    n.append(...kids);
    return n;
  };

  const ICONS = {
    edit: "M3 17.25V21h3.75L17.81 9.94l-3.75-3.75L3 17.25zM20.71 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75 1.83-1.83z",
    remove: "M6 19a2 2 0 0 0 2 2h8a2 2 0 0 0 2-2V7H6v12zM19 4h-3.5l-1-1h-5l-1 1H5v2h14V4z",
  };

  const iconButton = (kind, label, onClick) => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("aria-hidden", "true");
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("d", ICONS[kind]);
    svg.append(path);
    const b = el("button", { type: "button", className: "mk-icon-btn mk-small", title: label });
    b.setAttribute("aria-label", label);
    b.append(svg);
    b.addEventListener("click", onClick);
    return b;
  };

  // confirmRow puts a question with the action and Cancel in the place of a
  // row, and puts the row back on Cancel.
  const confirmRow = (li, question, action, run) => {
    const keep = [...li.childNodes];
    const yes = el("button", { type: "button", className: "mk-button account-danger" }, action);
    const no = el("button", { type: "button", className: "mk-button" }, "Cancel");
    li.replaceChildren(el("span", {}, question), yes, no);
    no.addEventListener("click", () => li.replaceChildren(...keep));
    yes.addEventListener("click", async () => {
      yes.disabled = no.disabled = true;
      if (!(await run())) li.replaceChildren(...keep);
    });
    no.focus();
  };

  // renameRow puts a labeled field with Save and Cancel in the place of a
  // row.
  const renameRow = (li, label, value, run) => {
    const keep = [...li.childNodes];
    const id = "account-rename-" + Math.random().toString(36).slice(2);
    const input = el("input", { id, className: "account-input", value, maxLength: 32 });
    const form = el(
      "form",
      { className: "account-row" },
      el("label", { htmlFor: id, className: "account-inline" }, label),
      input,
      el("button", { type: "submit", className: "mk-button mk-primary" }, "Save"),
    );
    const no = el("button", { type: "button", className: "mk-button" }, "Cancel");
    form.append(no);
    li.replaceChildren(form);
    no.addEventListener("click", () => li.replaceChildren(...keep));
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (!(await run(input.value.trim()))) input.focus();
    });
    input.focus();
    input.select();
  };

  const signedOut = () => {
    say("");
    $("account-signin-link").href = `${login}/?return=${encodeURIComponent(back)}`;
    $("account-signin").hidden = false;
  };

  // Profile.

  let me = {};

  const showAvatar = (a) => {
    const img = $("account-avatar").querySelector("img");
    if (a && a.image) {
      img.src = a.image;
      img.style.cssText = a.style || "";
      img.hidden = false;
    } else {
      img.hidden = true;
    }
  };

  // The decks profile page has the user name in its URL. Without sharing
  // only the reader sees it.
  const profileLink = (username) => {
    $("account-profile-row").hidden = !username;
    if (username) $("account-profile").href = decks + "/u/" + encodeURIComponent(username);
  };

  const profile = (data) => {
    me = data;
    const user = data.user || {};
    $("account-name").textContent = user.name || "No name";
    $("account-username").textContent = user.username ? "@" + user.username : "No user name yet";
    $("account-name-input").value = user.name || "";
    $("account-username-input").value = user.username || "";
    showAvatar(user.avatar);
    profileLink(user.username);
    identities();
    if (data.urls && data.urls.reauth) $("account-reauth-link").href = data.urls.reauth;
  };

  $("account-name-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = $("account-name-input").value.trim();
    const r = await call(login + "/api/me", { method: "PATCH", ...json({ name }) });
    if (!r.ok) return say("The name was not saved. Try again.");
    $("account-name").textContent = (await r.json()).name || name;
    say("Name saved.");
  });

  const usernameErrors = {
    ubad: "A user name has 3 to 20 letters (a-z), digits, - and _, and starts with a letter or a digit.",
    ureserved: "That user name is reserved. Pick another one.",
    utaken: "Another account has that user name. Pick another one.",
  };

  $("account-username-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const username = $("account-username-input").value.trim();
    const r = await call(login + "/api/me/username", { method: "PUT", ...json({ username }) });
    const body = await r.json().catch(() => ({}));
    if (!r.ok) return say(usernameErrors[body.error] || "The user name was not saved. Try again.");
    $("account-username").textContent = "@" + body.username;
    profileLink(body.username);
    say("Your user name is saved.");
  });

  $("account-avatar-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const list = $("account-avatar-results");
    const q = $("account-avatar-input").value.trim();
    const r = await call(login + "/api/avatars?q=" + encodeURIComponent(q));
    if (!r.ok) return say("The search did not answer. Try again.");
    const { results = [] } = await r.json();
    list.replaceChildren(
      ...results.map((a) => {
        const img = el("img", { src: a.image, alt: "", loading: "lazy" });
        img.style.cssText = a.style || "";
        const pick = el(
          "button",
          { type: "button", className: "account-avatar-pick", title: a.title || a.card },
          el("span", { className: "mk-avatar" }, img),
          el("span", {}, a.title || a.card),
        );
        pick.addEventListener("click", async () => {
          const put = await call(login + "/api/me/avatar", {
            method: "PUT",
            ...json({ card: a.card }),
          });
          if (!put.ok) return say("The picture was not saved. Try again.");
          showAvatar((await put.json()).avatar);
          list.replaceChildren();
          say("Your picture is changed.");
        });
        return el("li", {}, pick);
      }),
    );
    say(results.length ? "" : "No card has that name.");
  });

  // Sign-in methods.

  const identities = () => {
    const ids = me.identities || [];
    $("account-identities").replaceChildren(
      ...ids.map((id) => {
        const li = el("li", { className: "account-item" });
        const text = el(
          "span",
          { className: "account-item-text" },
          el("strong", {}, id.label || id.provider),
          id.email || id.name
            ? el("span", { className: "account-muted" }, id.email || id.name)
            : "",
        );
        li.append(text);
        if (ids.length > 1) {
          li.append(
            iconButton("remove", "Remove " + (id.label || id.provider), () =>
              confirmRow(li, "Remove this sign-in method?", "Remove", async () => {
                const r = await call(login + "/api/identities/" + encodeURIComponent(id.id), {
                  method: "DELETE",
                });
                if (!r.ok) {
                  say("The sign-in method was not removed. Try again.");
                  return false;
                }
                me.identities = ids.filter((x) => x.id !== id.id);
                identities();
                say("The sign-in method is removed.");
                return true;
              }),
            ),
          );
        }
        return li;
      }),
    );
    if (ids.length === 1) {
      $("account-identities").append(
        el("li", { className: "account-muted" }, "You cannot remove your only sign-in method."),
      );
    }

    const options = me.linkOptions || [];
    const forms = options.map((o) => {
      const f = el("form", { method: "post", action: o.start });
      f.append(
        el("input", { type: "hidden", name: "intent", value: "link" }),
        el("button", { type: "submit", className: "mk-button" }, "Add " + o.label),
      );
      return f;
    });
    if (me.email && me.urls && me.urls.linkEmail) {
      forms.push(
        el("a", { className: "mk-button", href: me.urls.linkEmail }, "Add an email address"),
      );
    }
    $("account-link-options").replaceChildren(...forms);
    $("account-link").hidden = forms.length === 0;
  };

  // Sharing.

  // sites are the share settings of each site: the URL of its JSON setting.
  const sites = { decks: decks + "/api/sharing" };
  const boxes = [...document.querySelectorAll("[data-share]")];
  const all = $("account-share-all");
  const syncAll = () => {
    all.checked = boxes.every((b) => b.checked);
    all.indeterminate = !all.checked && boxes.some((b) => b.checked);
  };

  const setShare = async (box, on) => {
    box.disabled = true;
    try {
      const r = await call(sites[box.dataset.share], { method: "PUT", ...json({ share: on }) });
      if (r.status === 409) throw new Error("no_username");
      if (!r.ok) throw new Error(String(r.status));
      box.checked = (await r.json()).share;
      say(box.checked ? "Sharing is on." : "Sharing is off.");
    } catch (err) {
      box.checked = !on;
      say(
        err.message === "no_username"
          ? "Pick a user name first: your shared pages use it."
          : "The sharing setting was not saved. Try again.",
      );
    } finally {
      box.disabled = false;
      syncAll();
    }
  };

  for (const box of boxes) box.addEventListener("change", () => setShare(box, box.checked));
  all.addEventListener("change", () =>
    Promise.all(
      boxes.filter((b) => b.checked !== all.checked).map((b) => setShare(b, all.checked)),
    ),
  );

  const loadShares = () =>
    Promise.all(
      boxes.map(async (box) => {
        try {
          const r = await call(sites[box.dataset.share]);
          box.checked = r.ok && (await r.json()).share === true;
        } catch {
          box.disabled = true;
        }
      }),
    ).then(syncAll);

  // Decks: tags and details.

  const deckChange = async (args) => {
    let r;
    try {
      r = await call(decks + "/api/account", { method: "POST", ...json(args) });
    } catch {
      say("Decks did not answer. Try again later.");
      return false;
    }
    const state = await r.json().catch(() => ({}));
    if (!r.ok) {
      say(state.error || "The change did not save. Try again later.");
      return false;
    }
    deckState(state);
    say(state.saved || "Saved.");
    return true;
  };

  const deckState = (st) => {
    const n = st.decks || 0;
    $("account-decks-count").textContent =
      n === 1 ? "You marked 1 deck Mine." : `You marked ${n} decks Mine.`;
    const share = boxes.find((b) => b.dataset.share === "decks");
    if (share) {
      share.checked = st.share === true;
      syncAll();
    }

    const tags = st.tags || [];
    $("account-tags").replaceChildren(
      ...(tags.length
        ? tags.map((t) => {
            const li = el("li", { className: "account-item" });
            li.append(
              el(
                "a",
                {
                  className: "account-chip",
                  href: decks + "/?q=" + encodeURIComponent("tag:" + t.name),
                },
                t.name,
              ),
              el(
                "span",
                { className: "account-muted" },
                t.decks === 1 ? "1 deck" : `${t.decks} decks`,
              ),
              iconButton("edit", "Rename the tag " + t.name, () =>
                renameRow(li, "New name", t.name, (to) =>
                  deckChange({ op: "rename", tag: t.name, to }),
                ),
              ),
              iconButton("remove", "Remove the tag " + t.name, () =>
                confirmRow(li, `Remove the tag ${t.name} from all its decks?`, "Remove", () =>
                  deckChange({ op: "deltag", tag: t.name }),
                ),
              ),
            );
            return li;
          })
        : [el("li", { className: "account-muted" }, "No tags yet. Add a tag on a deck page.")]),
    );

    const fields = st.fields || [];
    $("account-fields").replaceChildren(
      ...(fields.length
        ? fields.map((f) => {
            const li = el("li", { className: "account-item" });
            li.append(
              el(
                "span",
                { className: "account-item-text" },
                el("strong", {}, f.label),
                el(
                  "span",
                  { className: "account-muted" },
                  `my.${f.name} · ${f.number ? "number" : "text"} · ${f.decks === 1 ? "1 deck" : `${f.decks} decks`}`,
                ),
              ),
              iconButton("edit", "Rename the detail " + f.label, () =>
                renameRow(li, "New name", f.label, (to) =>
                  deckChange({ op: "renamefield", field: f.name, to }),
                ),
              ),
              iconButton("remove", "Delete the detail " + f.label, () =>
                confirmRow(li, `Delete the detail ${f.label} and its values?`, "Delete", () =>
                  deckChange({ op: "delfield", field: f.name }),
                ),
              ),
            );
            return li;
          })
        : [el("li", { className: "account-muted" }, "No details yet.")]),
    );
  };

  $("account-field-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const field = $("account-field-input").value.trim();
    if (field === "") return;
    if (await deckChange({ op: "addfield", field, kind: $("account-field-kind").value })) {
      $("account-field-input").value = "";
    }
  });

  const loadDecks = async () => {
    try {
      const r = await call(decks + "/api/account");
      if (r.ok) return deckState(await r.json());
    } catch {
      // The message below covers a failed call.
    }
    $("account-decks-count").textContent = "Your deck data is not available now. Try again later.";
  };

  // Your data.

  for (const b of document.querySelectorAll("[data-confirm]")) {
    b.addEventListener("click", () => {
      for (const c of document.querySelectorAll(".account-confirm")) c.hidden = true;
      const box = $(b.dataset.confirm);
      box.hidden = false;
      box.querySelector("[data-cancel]").focus();
    });
  }
  for (const b of document.querySelectorAll("[data-cancel]")) {
    b.addEventListener("click", () => (b.closest(".account-confirm").hidden = true));
  }

  const acts = {
    "logout-all": async () => {
      const r = await call(login + "/api/logout-all", { method: "POST" });
      if (!r.ok) return say("The sign-out did not work. Try again.");
      location.assign(back);
    },
    "delete-decks": async () => {
      if (await deckChange({ op: "delete" })) say("Your deck data is deleted.");
    },
    "delete-account": async () => {
      const r = await call(login + "/api/me", { method: "DELETE", ...json({ confirm: "delete" }) });
      if (r.status === 403) {
        $("account-reauth").hidden = false;
        return say("Sign in again to delete the account.");
      }
      if (!r.ok && r.status !== 202) return say("The account was not deleted. Try again.");
      $("account-body").hidden = true;
      const body = r.status === 202 ? await r.json().catch(() => ({})) : {};
      say("Your account and its data are deleted. " + (body.note || ""));
    },
  };

  for (const b of document.querySelectorAll("[data-act]")) {
    b.addEventListener("click", async () => {
      b.disabled = true;
      try {
        await acts[b.dataset.act]();
      } finally {
        b.disabled = false;
        b.closest(".account-confirm").hidden = true;
      }
    });
  }

  // Without the hint cookie the reader is signed out: the page asks login
  // nothing, as the header does.
  const hinted = document.cookie.split(/;\s*/).some((c) => c.startsWith(hint + "="));

  (async () => {
    if (!hinted) return signedOut();
    let r;
    try {
      r = await call(login + "/api/me");
    } catch {
      return say("The account service did not answer. Try again later.");
    }
    if (r.status === 401) return signedOut();
    if (!r.ok) return say("The account service did not answer. Try again later.");
    profile(await r.json());
    $("account-body").hidden = false;

    const q = new URLSearchParams(location.search);
    say(notices[q.get("n")] || notices[q.get("e")] || "");
    if (q.has("n") || q.has("e")) history.replaceState(null, "", location.pathname);

    await Promise.all([loadShares(), loadDecks()]);
  })();
})();
