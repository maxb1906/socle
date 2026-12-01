/* Kit d'interface commun des suites. Aucune ressource externe, aucun appel
 * réseau : le pont `Casse.call` passe par Wails (window.go.wailsgui.Bridge)
 * ou par l'hôte WebView2 nu de Feuillet (window.chrome.webview). */
(function (root) {
  "use strict";
  const listeners = {};
  const pending = {};
  let seq = 0;
  let messages = {};

  function transport() {
    if (root.go && root.go.wailsgui && root.go.wailsgui.Bridge) return "wails";
    if (root.chrome && root.chrome.webview && root.__casseHost) return "edge";
    if (root.__casseMock) return "mock";
    return "none";
  }

  // Réponses et événements de l'hôte WebView2 nu.
  root.__casseReply = function (id, ok, payload) {
    const p = pending[id];
    if (!p) return;
    delete pending[id];
    if (ok) p.resolve(payload); else p.reject(new Error(payload));
  };
  root.__casseEvent = function (name, payload) { emitLocal(name, payload); };

  function emitLocal(name, payload) {
    (listeners[name] || []).forEach((cb) => { try { cb(payload); } catch (e) { console.error(e); } });
  }

  async function call(method, args) {
    const json = JSON.stringify(args === undefined ? null : args);
    switch (transport()) {
      case "wails": {
        const s = await root.go.wailsgui.Bridge.Call(method, json);
        return s === "" ? null : JSON.parse(s);
      }
      case "edge":
        return new Promise((resolve, reject) => {
          const id = String(++seq);
          pending[id] = { resolve: (s) => resolve(s === "" ? null : JSON.parse(s)), reject };
          root.chrome.webview.postMessage(JSON.stringify({ id, method, args: json }));
        });
      case "mock":
        return root.__casseMock(method, args);
    }
    throw new Error("pont indisponible");
  }

  function on(name, cb) {
    (listeners[name] = listeners[name] || []).push(cb);
    if (transport() === "wails" && root.runtime && root.runtime.EventsOn && listeners[name].length === 1) {
      root.runtime.EventsOn(name, (data) => emitLocal(name, data));
    }
  }

  function t(key, ...args) {
    let s = messages[key];
    if (s === undefined) return key;
    let i = 0;
    return s.replace(/%%|%[sdvq]/g, (m) => (m === "%%" ? "%" : String(args[i++])));
  }

  function el(tag, attrs, ...children) {
    const e = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === undefined || v === null || v === false) continue;
        if (k === "class") e.className = v;
        else if (k === "text") e.textContent = v;
        else if (k.startsWith("on") && typeof v === "function") e.addEventListener(k.slice(2), v);
        else if (k === "style" && typeof v === "object") Object.assign(e.style, v);
        else e.setAttribute(k, v === true ? "" : v);
      }
    }
    for (const c of children.flat(Infinity)) {
      if (c === null || c === undefined || c === false) continue;
      e.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
    }
    return e;
  }

  function applyI18n(rootEl) {
    (rootEl || document).querySelectorAll("[data-i18n]").forEach((n) => { n.textContent = t(n.dataset.i18n); });
    (rootEl || document).querySelectorAll("[data-i18n-ph]").forEach((n) => { n.placeholder = t(n.dataset.i18nPh); });
    (rootEl || document).querySelectorAll("[data-i18n-title]").forEach((n) => { n.title = t(n.dataset.i18nTitle); });
  }

  function toast(msg, ms) {
    const n = el("div", { class: "cx-toast", role: "status" }, msg);
    document.body.appendChild(n);
    setTimeout(() => n.remove(), ms || 2600);
  }

  function modal(title, body, buttons) {
    return new Promise((resolve) => {
      const close = (v) => { ov.remove(); resolve(v); };
      const foot = el("footer", null, (buttons || [{ label: t("app.close"), value: true, pri: true }]).map((b) =>
        el("button", { class: "cx-btn" + (b.pri ? " pri" : "") + (b.danger ? " danger" : ""), onclick: () => close(b.value) }, b.label)));
      const ov = el("div", { class: "cx-overlay", role: "dialog", "aria-modal": "true" },
        el("div", { class: "cx-modal" }, el("header", null, title), el("div", { class: "body" }, body), foot));
      ov.addEventListener("keydown", (e) => { if (e.key === "Escape") close(buttons ? buttons.find((b) => b.cancel)?.value : true); });
      document.body.appendChild(ov);
      const f = foot.querySelector(".pri") || foot.querySelector("button");
      if (f) f.focus();
    });
  }

  function sevBadge(sev) { return el("span", { class: "cx-badge " + sev }, t("sev." + sev)); }

  function finding(f) {
    const ev = f.evidence ? Object.entries(f.evidence) : [];
    return el("div", { class: "cx-finding " + f.severity },
      el("h3", null, sevBadge(f.severity), " ", f.title, f.subject ? el("span", { class: "cx-mut" }, " — " + f.subject) : null),
      f.detail ? el("p", null, f.detail) : null,
      f.remediation ? el("p", { class: "rem" }, "→ " + f.remediation) : null,
      f.needs_admin ? el("p", { class: "cx-mut" }, "⚠ " + t("app.admin.needed")) : null,
      ev.length ? el("details", null, el("summary", { class: "cx-mut" }, t("app.details")),
        el("dl", { class: "cx-kv cx-mono" }, ev.map(([k, v]) => [el("dt", null, k), el("dd", null, v)]))) : null,
      el("div", { class: "code" }, f.code + (f.source ? " · " + f.source : "")));
  }

  function findings(container, list) {
    container.replaceChildren();
    if (!list || !list.length) { container.appendChild(el("p", { class: "cx-mut" }, t("app.none"))); return; }
    list.forEach((f) => container.appendChild(finding(f)));
  }

  /* Tableau triable/filtrable. columns: [{key,label,render?,sort?}] */
  function table(columns, rows, opts) {
    opts = opts || {};
    let sortKey = opts.sortKey || null, dir = 1, filter = "";
    const tbody = el("tbody");
    const ths = columns.map((c) => el("th", { onclick: () => { dir = sortKey === c.key ? -dir : 1; sortKey = c.key; draw(); } }, c.label));
    const tbl = el("table", { class: "cx-table" }, el("thead", null, el("tr", null, ths)), tbody);
    const val = (r, c) => (c.sort ? c.sort(r) : r[c.key]);
    function draw() {
      let data = rows.slice();
      if (filter) data = data.filter((r) => columns.some((c) => String(r[c.key] ?? "").toLowerCase().includes(filter)));
      if (sortKey) {
        const c = columns.find((x) => x.key === sortKey);
        data.sort((a, b) => {
          const x = val(a, c), y = val(b, c);
          return (typeof x === "number" && typeof y === "number" ? x - y : String(x ?? "").localeCompare(String(y ?? ""), undefined, { numeric: true })) * dir;
        });
      }
      ths.forEach((th, i) => { th.className = columns[i].key === sortKey ? (dir > 0 ? "asc" : "desc") : ""; });
      tbody.replaceChildren(...data.map((r) => el("tr", opts.rowClick ? { onclick: () => opts.rowClick(r), style: { cursor: "pointer" } } : null,
        columns.map((c) => el("td", null, c.render ? c.render(r) : (r[c.key] ?? ""))))));
      if (!data.length) tbody.appendChild(el("tr", null, el("td", { colspan: columns.length, class: "cx-mut" }, t("app.none"))));
    }
    draw();
    if (!opts.filter) return tbl;
    const inp = el("input", { class: "cx-in", placeholder: t("app.filter"), oninput: (e) => { filter = e.target.value.toLowerCase(); draw(); } });
    return el("div", null, el("div", { class: "cx-row", style: { marginBottom: "6px" } }, inp), tbl);
  }

  function kv(pairs) {
    return el("dl", { class: "cx-kv" }, pairs.filter((p) => p && p[1] !== undefined && p[1] !== null && p[1] !== "")
      .map(([k, v]) => [el("dt", null, k), el("dd", null, v instanceof Node ? v : String(v))]));
  }

  function gauge(pct, label) {
    const cls = pct === null || pct === undefined ? "" : pct <= 0 ? "empty" : pct < 15 ? "low" : "";
    const w = pct === null || pct === undefined ? 0 : Math.max(0, Math.min(100, pct));
    return el("div", { class: "cx-row" }, el("div", { class: "cx-gauge " + cls, title: label || "" }, el("i", { style: { width: w + "%" } })),
      el("span", { class: "cx-mono" }, label || ""));
  }

  async function busy(container, promise, msg) {
    container.replaceChildren(el("div", { class: "cx-busy" }, el("div", { class: "cx-spin" }), msg || t("app.loading")));
    try { return await promise; } catch (e) { container.replaceChildren(el("p", { class: "cx-err" }, t("app.error") + " : " + (e.message || e))); throw e; }
  }

  function errorBox(e) { return el("p", { class: "cx-err" }, t("app.error") + " : " + (e && e.message ? e.message : e)); }

  async function copy(text) {
    try { await navigator.clipboard.writeText(text); toast(t("app.copied")); }
    catch (_) {
      const ta = el("textarea", { style: { position: "fixed", opacity: "0" } }); ta.value = text; document.body.appendChild(ta);
      ta.select(); document.execCommand("copy"); ta.remove(); toast(t("app.copied"));
    }
  }

  /* Barre d'export d'un rapport : JSON, HTML, ticket. getReport() → objet rapport. */
  function reportBar(getReport) {
    const save = async (format) => {
      try { const p = await call("report.save", { report: getReport(), format }); if (p) toast(t("app.saved", p)); }
      catch (e) { toast(t("app.error") + " : " + e.message, 5000); }
    };
    return el("div", { class: "cx-row" },
      el("button", { class: "cx-btn", onclick: () => save("html") }, t("app.export.html")),
      el("button", { class: "cx-btn", onclick: () => save("json") }, t("app.export.json")),
      el("button", { class: "cx-btn pri", onclick: async () => copy(await call("report.ticket", getReport())) }, t("app.export.ticket")));
  }

  function reportView(container, rep) {
    container.replaceChildren();
    const fl = el("div");
    findings(fl, rep.findings);
    container.append(el("div", { class: "cx-panel" }, el("div", { class: "cx-row" }, el("h2", { class: "cx-grow" }, t("app.findings")), reportBar(() => rep)), fl));
    if (rep.limits && rep.limits.length) {
      container.append(el("div", { class: "cx-panel cx-limits" }, el("h2", null, t("app.limits")), el("ul", null, rep.limits.map((l) => el("li", null, l)))));
    }
    (rep.sections || []).forEach((s) => container.append(sectionView(s)));
    if (rep.actions && rep.actions.length) {
      container.append(el("div", { class: "cx-panel" }, el("h2", null, t("app.journal")),
        table([{ key: "time", label: "⏱", render: (a) => new Date(a.time).toLocaleTimeString() }, { key: "action", label: t("app.col.action") }, { key: "phase", label: t("app.col.phase") }, { key: "target", label: t("app.col.target") }, { key: "error", label: "" }], rep.actions)));
    }
  }

  function sectionView(s) {
    return el("div", { class: "cx-panel" }, el("h2", null, s.title),
      s.text ? el("p", { style: { whiteSpace: "pre-wrap" } }, s.text) : null,
      s.kv ? kv(s.kv) : null,
      (s.tables || []).map((tb) => {
        const rows = (tb.rows || []).map((r) => Object.assign({}, r));
        return table((tb.columns || []).map((c, i) => ({ key: i, label: c })), rows, { filter: rows.length > 15 });
      }),
      (s.children || []).map(sectionView));
  }

  /* Dialogue de confirmation safety (simulation → récapitulatif → confirmation). */
  function safetyDialog(summary) {
    const body = el("div", null, el("p", null, t("safety.intro")),
      summary.steps.map((s, i) => el("div", { class: "cx-step" + (s.destructive ? " destructive" : "") },
        el("b", null, (i + 1) + ". " + s.description),
        s.target ? el("div", { class: "cx-mono cx-mut" }, "→ " + s.target) : null,
        el("div", { class: "cx-row" }, s.destructive ? el("span", { class: "cx-badge problem" }, t("safety.destructive")) : null,
          s.has_backup ? el("span", { class: "cx-badge ok" }, t("safety.backup")) : null,
          s.needs_admin ? el("span", { class: "cx-badge warning" }, t("app.admin.needed")) : null),
        s.effects && s.effects.length ? el("ul", { class: "cx-mono" }, s.effects.map((e) => el("li", null, e))) : null,
        s.sim_error ? el("p", { class: "cx-err" }, s.sim_error) : null)),
      (summary.warnings || []).map((w) => el("p", { class: "cx-limits" }, "⚠ " + w)));
    return modal(t("safety.title") + " — " + summary.title, body, [
      { label: t("app.cancel"), value: false, cancel: true },
      { label: t("safety.confirm"), value: true, danger: summary.steps.some((s) => s.destructive), pri: !summary.steps.some((s) => s.destructive) }]);
  }

  /* Onglets. tabs: [{id,label,render(container)}] */
  function tabs(nav, main, list) {
    const rendered = {};
    function show(id) {
      nav.querySelectorAll("button").forEach((b) => b.classList.toggle("on", b.dataset.id === id));
      main.querySelectorAll(":scope > section[data-tab]").forEach((s) => (s.hidden = s.dataset.tab !== id));
      if (!rendered[id]) { rendered[id] = true; list.find((x) => x.id === id).render(main.querySelector(`section[data-tab="${id}"]`)); }
    }
    nav.replaceChildren(...list.map((x) => el("button", { "data-id": x.id, onclick: () => show(x.id) }, x.label)));
    main.replaceChildren(...list.map((x) => el("section", { "data-tab": x.id, hidden: true })));
    show(list[0].id);
    return { show, reset: () => { Object.keys(rendered).forEach((k) => delete rendered[k]); } };
  }

  /* Initialisation : en-tête, langue, badges, À propos, écoute safety. */
  async function init(opts) {
    opts = opts || {};
    // Délai de garde : sans réponse de l'hôte, afficher une erreur plutôt
    // qu'une fenêtre vide.
    const info = await Promise.race([call("app.info"), new Promise((_, rej) =>
      setTimeout(() => rej(new Error("pas de réponse de l'hôte (" + transport() + ")")), 15000))]);
    messages = info.messages || {};
    Casse.info = info;
    document.documentElement.lang = info.lang;
    document.title = info.title;
    on("safety:confirm", async (ev) => { const ok = await safetyDialog(ev.summary); await call("safety.answer", { id: ev.id, ok: !!ok }); });
    const top = document.querySelector("header.cx-top");
    if (top) {
      const sel = el("select", { class: "cx-in", "aria-label": t("app.language"), onchange: async (e) => {
        const r = await call("app.setLang", { lang: e.target.value }); messages = r.messages; Casse.info.lang = r.lang;
        document.documentElement.lang = r.lang;
        if (r.title) { Casse.info.title = r.title; document.title = r.title; const h = top.querySelector("h1"); if (h) h.textContent = r.title; }
        applyI18n(); if (opts.onLang) opts.onLang(r.lang);
      } }, info.langs.map((l) => el("option", { value: l, selected: l === info.lang }, l.toUpperCase())));
      top.replaceChildren(...[el("div", { class: "cx-logo" }, (opts.letter || info.tool[0]).toUpperCase()), el("h1", null, info.title),
        info.offline ? el("span", { class: "cx-badge off", "data-i18n": "app.offline" }, t("app.offline")) : null,
        el("span", { class: "cx-badge " + (info.system.elevated ? "warning" : "mut"), "data-i18n": info.system.elevated ? "app.admin.yes" : "app.admin.no" }),
        el("span", { class: "sp" }), opts.extra || null, sel,
        el("button", { class: "cx-btn", "data-i18n": "app.about", onclick: about })].filter(Boolean));
    }
    applyI18n();
    return info;
  }

  function about() {
    const b = Casse.info.build;
    return modal(t("app.about") + " — " + Casse.info.title, el("div", null,
      kv([[t("app.version"), b.version], ["Commit", b.commit], ["Build", b.date], ["Go", b.go], ["OS/Arch", b.os + "/" + b.arch],
        [t("app.journal"), Casse.info.journal || "—"]]),
      el("h3", null, t("app.sha256")), el("p", { class: "cx-mono", style: { wordBreak: "break-all" } }, b.sha256 || "—"),
      el("p", { class: "cx-mut" }, t("app.sha256.hint"))));
  }

  function dropZone(node, onFiles) {
    node.addEventListener("dragover", (e) => { e.preventDefault(); node.classList.add("hover"); });
    node.addEventListener("dragleave", () => node.classList.remove("hover"));
    node.addEventListener("drop", (e) => { e.preventDefault(); node.classList.remove("hover"); onFiles(e.dataTransfer.files); });
  }

  const Casse = { call, on, t, el, applyI18n, toast, modal, sevBadge, finding, findings, table, kv, gauge, busy, errorBox,
    copy, reportBar, reportView, sectionView, safetyDialog, tabs, init, about, dropZone, transport,
    _setMessages: (m) => { messages = m; }, _emit: emitLocal };
  root.Casse = Casse;
  if (typeof module !== "undefined") module.exports = Casse;
})(typeof window !== "undefined" ? window : globalThis);
