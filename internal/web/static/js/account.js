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

  const signedOut = () => {
    say("");
    $("account-signin-link").href = `${login}/?return=${encodeURIComponent(back)}`;
    $("account-signin").hidden = false;
  };

  const profile = (me) => {
    const user = me.user || {};
    $("account-name").textContent = user.name || "No name";
    $("account-username").textContent = user.username ? "@" + user.username : "No user name yet";
    $("account-name-input").value = user.name || "";
  };

  $("account-name-form").addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = $("account-name-input").value.trim();
    const r = await call(login + "/api/me", { method: "PATCH", ...json({ name }) });
    if (!r.ok) return say("The name was not saved. Try again.");
    $("account-name").textContent = (await r.json()).name || name;
    say("Name saved.");
  });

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
      if (!r.ok) throw new Error(String(r.status));
      box.checked = (await r.json()).share;
      say(box.checked ? "Sharing is on." : "Sharing is off.");
    } catch {
      say("The sharing setting was not saved. Try again.");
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
    say("");
    await loadShares();
  })();
})();
