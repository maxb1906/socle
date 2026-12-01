// Bibliothèque commune des interfaces Établi (sans dépendance).
(function () {
  const E = {};
  let msgs = {};
  let langListeners = [];
  E.info = null;

  E.common = () => window.go.gui.UI;
  E.app = () => window.go.main.App;

  E.t = function (key, vars) {
    let s = msgs[key] !== undefined ? msgs[key] : key;
    if (vars) for (const k in vars) s = s.split('{' + k + '}').join(String(vars[k]));
    return s;
  };
  E.lang = () => (E.info ? E.info.lang : 'fr');
  E.txt = function (t) {
    if (!t) return '';
    if (typeof t === 'string') return t;
    const l = E.lang();
    return (l === 'nl' ? t.nl || t.en || t.fr : l === 'en' ? t.en || t.fr : t.fr || t.en) || '';
  };

  E.el = function (tag, attrs, ...children) {
    const n = document.createElement(tag);
    if (attrs) for (const k in attrs) {
      const v = attrs[k];
      if (v === undefined || v === null || v === false) continue;
      if (k === 'class') n.className = v;
      else if (k.startsWith('on')) n.addEventListener(k.slice(2), v);
      else if (k === 'html') n.innerHTML = v;
      else if (k === 'value') n.value = v;
      else if (k === 'checked') n.checked = !!v;
      else n.setAttribute(k, v === true ? '' : v);
    }
    for (const c of children.flat()) {
      if (c === undefined || c === null || c === false) continue;
      n.appendChild(c instanceof Node ? c : document.createTextNode(String(c)));
    }
    return n;
  };
  E.clear = (n) => { while (n.firstChild) n.removeChild(n.firstChild); return n; };
  E.$ = (sel) => document.querySelector(sel);

  E.size = function (n) {
    n = Number(n) || 0;
    const u = E.lang() === 'fr' ? ['o', 'Ko', 'Mo', 'Go', 'To'] : ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
    return (i === 0 ? n : n.toFixed(1)) + ' ' + u[i];
  };
  E.date = (s) => { if (!s) return ''; const d = new Date(s); return isNaN(d) || d.getFullYear() < 1990 ? '' : d.toLocaleString(E.lang() === 'en' ? 'en-GB' : E.lang() === 'nl' ? 'nl-BE' : 'fr-FR'); };

  E.toast = function (msg, level) {
    let t = E.$('.toast');
    if (!t) { t = E.el('div', { class: 'toast' }); document.body.appendChild(t); }
    t.textContent = msg; t.className = 'toast show ' + (level || '');
    clearTimeout(t._h); t._h = setTimeout(() => t.classList.remove('show'), 3500);
  };
  E.err = (e) => E.toast(E.t('gui.error') + ' : ' + (e && e.message ? e.message : e), 'fail');

  // Un seul gestionnaire par événement : un nouvel abonnement remplace l'ancien.
  const offs = {};
  E.on = (ev, fn) => { if (offs[ev]) offs[ev](); offs[ev] = window.runtime.EventsOn(ev, fn); };

  E.sevLabel = (s) => E.t('sev.' + s);
  E.findings = function (list, opts) {
    opts = opts || {};
    if (!list || !list.length) return E.el('p', { class: 'empty' }, opts.empty || E.t('gui.empty'));
    return E.el('div', { class: 'findings' }, list.map((f) => E.el('div', { class: 'finding sev-' + f.severity },
      E.el('div', null, E.el('span', { class: 'sev' }, E.sevLabel(f.severity)), E.el('span', { class: 'title' }, E.txt(f.title))),
      E.txt(f.hint) ? E.el('div', { class: 'hint' }, E.txt(f.hint).split('\n').map((l) => E.el('div', null, '→ ' + l))) : null,
      f.link && opts.onLink ? E.el('div', { class: 'link' }, opts.onLink(f)) : null)));
  };

  E.table = function (headers, rows, classes) {
    if (!rows || !rows.length) return E.el('p', { class: 'empty' }, E.t('gui.empty'));
    return E.el('div', { style: 'overflow:auto' }, E.el('table', { class: 'grid' },
      E.el('thead', null, E.el('tr', null, headers.map((h) => E.el('th', null, h)))),
      E.el('tbody', null, rows.map((r, i) => E.el('tr', { class: classes ? classes[i] || '' : '' }, r.map((c) => E.el('td', null, c)))))));
  };

  E.kv = function (pairs) {
    return E.el('div', { class: 'kv' }, pairs.filter((p) => p).map((p) => [E.el('div', { class: 'k' }, p[0]), E.el('div', { class: 'v' }, p[1] === undefined || p[1] === null ? '' : p[1])]).flat());
  };

  E.panel = (title, ...children) => E.el('div', { class: 'panel' }, title ? E.el('h2', null, title) : null, ...children);

  E.progress = function () {
    const bar = E.el('div');
    const label = E.el('div', { class: 'small muted' });
    const box = E.el('div', null, E.el('div', { class: 'progress' }, bar), label);
    box.set = (pct, text) => { bar.style.width = Math.max(0, Math.min(100, pct)) + '%'; if (text !== undefined) label.textContent = text; };
    return box;
  };

  E.button = (label, onclick, cls) => E.el('button', { class: 'btn ' + (cls || ''), onclick }, label);

  // Encadré de confirmation : case à cocher + bouton (garde-fou d'écriture).
  E.confirmBox = function (text, buttonLabel, onConfirm) {
    const chk = E.el('input', { type: 'checkbox' });
    const btn = E.button(buttonLabel, () => { if (chk.checked) onConfirm(); }, 'danger');
    btn.disabled = true;
    chk.addEventListener('change', () => { btn.disabled = !chk.checked; });
    return E.el('div', { class: 'confirm' }, E.el('label', { class: 'chk' }, chk, text), E.el('div', { class: 'row', style: 'margin-top:8px' }, btn));
  };

  // Barre de résultats : ouvrir le rapport, le dossier, copier le Markdown.
  E.resultBar = function (out) {
    if (!out) return null;
    const sep = out.indexOf('\\') >= 0 ? '\\' : '/';
    return E.el('div', { class: 'row', style: 'margin-top:8px' },
      E.button(E.t('gui.open_report'), () => E.common().OpenPath(out + sep + 'report.html').catch(E.err), 'primary'),
      E.button(E.t('gui.open_out'), () => E.common().OpenPath(out).catch(E.err)),
      E.button(E.t('gui.ticket_md'), () => E.common().ReadText(out + sep + 'ticket.md').then((t) => E.common().CopyText(t)).then(() => E.toast(E.t('gui.copied'))).catch(E.err)),
      E.el('span', { class: 'small muted grow' }, out));
  };

  E.tabs = function (nav, main, tabs) {
    E.clear(nav);
    let current = null;
    const show = (id) => {
      current = id;
      for (const b of nav.children) b.classList.toggle('active', b.dataset.id === id);
      const tab = tabs.find((t) => t.id === id);
      E.clear(main);
      main.appendChild(tab.render());
    };
    for (const t of tabs) nav.appendChild(E.el('button', { 'data-id': t.id, onclick: () => show(t.id) }, t.label()));
    show(tabs[0].id);
    return { show, current: () => current, refresh: () => { E.tabs(nav, main, tabs).show(current); } };
  };

  E.onLang = (fn) => langListeners.push(fn);

  async function setLang(l) {
    msgs = await E.common().Messages(l);
    E.info = await E.common().Info();
    renderHeader();
    for (const fn of langListeners) fn();
  }

  function renderHeader() {
    const h = E.$('header.app');
    if (!h) return;
    const i = E.info;
    document.title = i.title + ' — Établi';
    E.clear(h).append(
      E.el('div', null, E.el('div', { class: 'name' }, i.title), E.el('div', { class: 'tag' }, E.t('tool.tagline'))),
      E.el('div', { class: 'grow' }),
      E.el('div', { class: 'host' }, E.el('div', null, i.host.name + ' — ' + i.host.os), E.el('div', null, i.host.user, ' ',
        E.el('span', { class: 'badge ' + (i.admin ? 'admin' : 'user') }, i.admin ? E.t('gui.admin_yes') : E.t('gui.admin_no')))),
      i.admin ? null : E.button(E.t('gui.relaunch_admin'), () => E.common().RelaunchAdmin().catch(E.err)),
      E.el('select', { onchange: (e) => setLang(e.target.value).catch(E.err) },
        E.el('option', { value: 'fr', selected: i.lang === 'fr' }, 'Français'),
        E.el('option', { value: 'nl', selected: i.lang === 'nl' }, 'Nederlands'),
        E.el('option', { value: 'en', selected: i.lang === 'en' }, 'English')));
  }

  E.init = async function (onReady) {
    const info = await E.common().Info();
    msgs = await E.common().Messages(info.lang);
    E.info = info;
    renderHeader();
    if (onReady) await onReady();
  };

  window.E = E;
})();
