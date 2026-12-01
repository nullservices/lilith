// Lilith item views: the paper doll, inventory / stash / cube / belt grids and
// the runes / gems / materials tabs, drawn from an armory snapshot
// (/api/armory). Exposes window.LilithItems.
(function () {
  const CELL = 28;
  const esc = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  const qClass = q => 'q-' + String(q || 'normal').toLowerCase().replace(/\s+/g, '');
  const img = it => '/items/' + encodeURIComponent(it.imageName || (it.name + '.webp'));

  // Paper doll slots: [bodyLocation, col, row, width, height] in cells.
  const DOLL = [
    ['left_arm', 0, 1, 2, 4], ['head', 3.5, 0, 2, 2], ['neck', 5.8, 0.4, 1, 1],
    ['torso', 3.5, 2.2, 2, 3], ['right_arm', 7, 1, 2, 4],
    ['gloves', 0, 5.5, 2, 2], ['left_ring', 2.25, 5.5, 1, 1], ['belt', 3.5, 5.5, 2, 1],
    ['right_ring', 5.75, 5.5, 1, 1], ['feet', 7, 5.5, 2, 2],
  ];
  const SLOT_LABEL = {left_arm: 'Weapon', right_arm: 'Shield', head: 'Helm', neck: 'Amulet', torso: 'Armor',
    gloves: 'Gloves', left_ring: 'Ring', right_ring: 'Ring', belt: 'Belt', feet: 'Boots'};

  const RUNES = ['El', 'Eld', 'Tir', 'Nef', 'Eth', 'Ith', 'Tal', 'Ral', 'Ort', 'Thul', 'Amn', 'Sol', 'Shael', 'Dol', 'Hel',
    'Io', 'Lum', 'Ko', 'Fal', 'Lem', 'Pul', 'Um', 'Mal', 'Ist', 'Gul', 'Vex', 'Ohm', 'Lo', 'Sur', 'Ber', 'Jah', 'Cham', 'Zod'];
  const GEMS = ['Amethyst', 'Topaz', 'Sapphire', 'Emerald', 'Ruby', 'Diamond', 'Skull'];
  const GRADES = ['Chipped', 'Flawed', '', 'Flawless', 'Perfect'];

  // ---------- tooltip ----------
  let tip, items = [];
  function ensureTip() {
    if (tip) return tip;
    tip = document.createElement('div');
    tip.className = 'lil-itip';
    document.body.appendChild(tip);
    document.addEventListener('mousemove', e => {
      const el = e.target.closest && e.target.closest('[data-lil-item]');
      if (!el) { tip.style.display = 'none'; return; }
      const it = items[+el.dataset.lilItem];
      if (!it) return;
      if (tip.dataset.for !== el.dataset.lilItem) { tip.innerHTML = tipHTML(it); tip.dataset.for = el.dataset.lilItem; }
      tip.style.display = 'block';
      const w = tip.offsetWidth, h = tip.offsetHeight;
      let x = e.clientX + 16, y = e.clientY + 14;
      if (x + w > innerWidth - 8) x = e.clientX - w - 16;
      if (y + h > innerHeight - 8) y = Math.max(8, innerHeight - h - 8);
      tip.style.left = x + 'px'; tip.style.top = y + 'px';
    });
    return tip;
  }
  function tipHTML(it) {
    const name = it.isRuneword ? (it.runewordName || it.name) : (it.identifiedName || it.name);
    const lines = [];
    if (it.quantity > 1) lines.push(`Quantity: ${it.quantity}`);
    if (it.defense) lines.push(`Defense: ${it.defense}`);
    if (it.maxDamage) lines.push(`Damage: ${it.minDamage}-${it.maxDamage}`);
    if (it.maxDurability) lines.push(`Durability: ${it.durability} of ${it.maxDurability}`);
    if (it.levelReq) lines.push(`Required level: ${it.levelReq}`);
    const stats = (it.stats || []).map(s => s.string).filter(s => s && !/^(Defense|Durability|Max Durability|Quantity)/i.test(s));
    const sockets = (it.sockets || []).map(s => s.identifiedName || s.name);
    return `<div class="lil-itip-name ${qClass(it.quality)}">${esc(name)}</div>` +
      (it.isRuneword || (it.identifiedName && it.identifiedName !== it.name) ? `<div class="lil-itip-base">${esc(it.name)}</div>` : '') +
      lines.map(l => `<div class="lil-itip-line">${esc(l)}</div>`).join('') +
      stats.map(l => `<div class="lil-itip-stat">${esc(l)}</div>`).join('') +
      (sockets.length ? `<div class="lil-itip-line">Socketed (${it.socketCount}): ${esc(sockets.join(', '))}</div>` : (it.hasSockets ? `<div class="lil-itip-line">Socketed (${it.socketCount})</div>` : '')) +
      (it.ethereal ? '<div class="lil-itip-eth">Ethereal (Cannot be Repaired)</div>' : '');
  }
  const ref = it => { items.push(it); return items.length - 1; };
  const qty = n => n > 1 ? `<span class="lil-icount">${n}</span>` : '';
  const piece = (it, x, y, w, h) =>
    `<div class="lil-ipiece ${qClass(it.quality)}${it.ethereal ? ' is-eth' : ''}" data-lil-item="${ref(it)}" style="left:${x * CELL}px;top:${y * CELL}px;width:${w * CELL}px;height:${h * CELL}px">` +
    `<img src="${img(it)}" alt="" loading="lazy" onerror="this.style.visibility='hidden'">${qty(it.quantity)}</div>`;

  // ---------- views ----------
  function grid(list, cols, rows, opts = {}) {
    const flip = !!opts.bottomUp;
    const body = (list || []).map(it => {
      const w = Math.max(1, it.width || 1), h = Math.max(1, it.height || 1);
      const x = it.position ? it.position.X : 0;
      let y = it.position ? it.position.Y : 0;
      if (flip) y = rows - 1 - y;
      return piece(it, x, y, w, h);
    }).join('');
    return `<div class="lil-igrid" style="width:${cols * CELL}px;height:${rows * CELL}px;--cell:${CELL}px">${body}</div>`;
  }
  function doll(list) {
    const by = {};
    (list || []).forEach(it => { by[it.bodyLocation] = it; });
    const slots = DOLL.map(([loc, x, y, w, h]) => {
      const it = by[loc];
      const frame = `<div class="lil-islot" style="left:${x * CELL}px;top:${y * CELL}px;width:${w * CELL}px;height:${h * CELL}px">` +
        (it ? '' : `<span>${SLOT_LABEL[loc]}</span>`) + '</div>';
      return frame + (it ? piece(it, x, y, w, h) : '');
    }).join('');
    return `<div class="lil-idoll" style="width:${9 * CELL}px;height:${7.5 * CELL}px">${slots}</div>`;
  }
  const box = (title, html, extra = '') => `<div class="lil-ibox${extra}"><div class="lil-ibox-title">${esc(title)}</div>${html}</div>`;

  // A fixed tab layout (runes / gems), counts summed across stacks.
  function fixedTab(list, names, cols) {
    const have = {};
    (list || []).forEach(it => { have[it.name] = it; have['#' + it.name] = (have['#' + it.name] || 0) + (it.quantity || 1); });
    const cells = names.map(n => {
      if (!n) return '<div class="lil-icell is-blank"></div>';
      const it = have[n], c = have['#' + n] || 0;
      const shown = it ? Object.assign({}, it, {quantity: c}) : {name: n, quality: 'normal', quantity: 0};
      return `<div class="lil-icell${c ? '' : ' is-none'}" ${c ? `data-lil-item="${ref(shown)}"` : `title="${esc(n.replace(/([a-z])([A-Z])/g, '$1 $2'))}: none"`}>` +
        `<img src="${img({name: n})}" alt="" loading="lazy" onerror="this.style.visibility='hidden'"><span class="lil-icount">${c}</span></div>`;
    }).join('');
    return `<div class="lil-ifixed" style="grid-template-columns:repeat(${cols},${CELL + 6}px)">${cells}</div>`;
  }
  function looseTab(list) {
    if (!list || !list.length) return '<div class="lil-empty">Empty.</div>';
    const merged = {};
    list.forEach(it => { if (merged[it.name]) merged[it.name].quantity += (it.quantity || 1); else merged[it.name] = Object.assign({}, it, {quantity: it.quantity || 1}); });
    return `<div class="lil-ifixed" style="grid-template-columns:repeat(auto-fill,${CELL + 6}px)">` +
      Object.values(merged).map(it => `<div class="lil-icell" data-lil-item="${ref(it)}"><img src="${img(it)}" alt="" loading="lazy" onerror="this.style.visibility='hidden'"><span class="lil-icount">${it.quantity}</span></div>`).join('') + '</div>';
  }

  function stashPages(a) {
    const pages = [{id: 'personal', label: 'Personal', items: a.stash}];
    for (let i = 1; i <= 6; i++) {
      const it = a['sharedStash' + i] || [];
      if (i <= 5 || it.length) pages.push({id: 'shared' + i, label: 'Shared ' + i, items: it});
    }
    pages.push({id: 'runes', label: 'Runes', items: a.runesTab, kind: 'runes'});
    pages.push({id: 'gems', label: 'Gems', items: a.gemsTab, kind: 'gems'});
    pages.push({id: 'materials', label: 'Materials', items: a.materialsTab, kind: 'materials'});
    return pages;
  }
  function pageBody(p) {
    ensureTip();
    if (p.kind === 'runes') return fixedTab(p.items, RUNES.map(r => r + 'Rune'), 8);
    if (p.kind === 'gems') return fixedTab(p.items, GEMS.flatMap(g => GRADES.map(gr => gr + g)), 5);
    if (p.kind === 'materials') return looseTab(p.items);
    return grid(p.items, 10, 10);
  }

  // render(target, armory, view, state): view = equipment | stash | resources.
  function render(target, a, view, state = {}) {
    ensureTip();
    items = [];
    if (view === 'equipment') {
      target.innerHTML = `<div class="lil-iwrap">` +
        box('Equipped', doll(a.equipped)) +
        (a.mercenary && a.mercenary.length ? box('Mercenary', doll(a.mercenary)) : '') +
        box('Inventory', grid(a.inventory, 10, 4)) +
        box('Belt', grid(a.belt, 4, 4, {bottomUp: true})) +
        (a.cube && a.cube.length ? box('Horadric Cube', grid(a.cube, 3, 4)) : '') + '</div>';
      return;
    }
    const pages = stashPages(a).filter(p => view === 'resources' ? p.kind : !p.kind);
    let cur = pages.find(p => p.id === state.page) || pages[0];
    const draw = () => {
      items = [];
      const gold = view === 'stash' ? (cur.id === 'personal' ? (a.stashedGold || [])[0] : (a.stashedGold || [])[+cur.id.slice(6)]) : null;
      target.innerHTML = `<div class="lil-istash"><div class="lil-itabs">` +
        pages.map(p => {
          const n = (p.items || []).reduce((s, it) => s + (p.kind ? (it.quantity || 1) : 1), 0);
          return `<button type="button" class="lil-btn${p === cur ? ' is-active' : ''}" data-page="${p.id}">${esc(p.label)}<small>${n}</small></button>`;
        }).join('') + `</div>` +
        (gold ? `<div class="lil-igold">Gold: <b>${Number(gold).toLocaleString()}</b></div>` : '') +
        `<div class="lil-ipage">${pageBody(cur)}</div></div>`;
      target.querySelectorAll('[data-page]').forEach(b => b.addEventListener('click', () => {
        cur = pages.find(p => p.id === b.dataset.page); state.page = cur.id; draw();
      }));
    };
    draw();
  }

  window.LilithItems = {render, grid, doll, stashPages, pageBody};
})();
