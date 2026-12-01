// Lilith AI assistant panel: streaming chat with tool activity, proposals the
// player accepts or declines, screenshots and provider settings.
(() => {
  'use strict';
  const $ = id => document.getElementById(id);
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
  const toolNames = {
    get_bot_state: 'bot state', get_character_list: 'characters', get_character_status: 'character status',
    get_character_gear: 'gear', get_run_history: 'run history', get_run_statistics: 'run statistics',
    get_drop_history: 'drop history', get_recent_log_errors: 'log errors', get_game_windows: 'game windows',
    search_knowledge: 'knowledge base', lookup_runeword: 'runeword', get_settings_and_routes: 'settings',
    get_action_journal: 'action journal', run_bot_command: 'bot command', propose_settings: 'settings proposal',
    propose_pickit: 'pickit proposal', propose_new_character: 'new character proposal', propose_test_run: 'test run proposal',
  };

  // Minimal Markdown: code, bold, italics, lists, line breaks.
  function md(text) {
    let h = esc(text);
    h = h.replace(/```([\s\S]*?)```/g, (_, c) => `<pre><code>${c}</code></pre>`);
    h = h.replace(/`([^`]+)`/g, '<code>$1</code>');
    h = h.replace(/\*\*([^*]+)\*\*/g, '<b>$1</b>').replace(/\*([^*]+)\*/g, '<i>$1</i>');
    h = h.replace(/^\s*[-*] (.+)$/gm, '<li>$1</li>').replace(/(<li>.*<\/li>\n?)+/g, m => `<ul>${m}</ul>`);
    return h.replace(/\n/g, '<br>');
  }

  window.LilithAI = {
    mount({getSelected, getNames}) {
      const log = $('lil-ai-log'), status = $('lil-ai-status'), charSel = $('lil-ai-character');
      let convId = '', busy = false, settings = null, image = null;

      const setStatus = (text, ok) => { status.textContent = text; status.style.color = ok ? 'var(--lil-ok)' : ''; };
      function fillCharacters() {
        const names = getNames(), cur = charSel.value || getSelected();
        charSel.innerHTML = names.map(n => `<option>${esc(n)}</option>`).join('');
        if (cur) charSel.value = cur;
      }
      setInterval(fillCharacters, 3000);
      setTimeout(fillCharacters, 500);

      function loadSettings() {
        fetch('/api/ai/settings').then(r => r.json()).then(s => {
          settings = s;
          const ready = !s.disabled && s.hasKey;
          setStatus(ready ? `${s.provider} · ${s.model}` : (s.disabled ? 'disabled' : 'not connected'), ready);
          $('lil-ai-connect').classList.toggle('lil-hidden', ready);
        }).catch(() => setStatus('no connection'));
      }
      loadSettings();

      function addBubble(role, html) {
        $('lil-ai-welcome')?.remove();
        const el = document.createElement('div');
        el.className = 'lil-msg ' + role;
        el.innerHTML = html;
        log.appendChild(el);
        log.scrollTop = log.scrollHeight;
        return el;
      }

      function proposalCard(id) {
        const card = document.createElement('div');
        card.className = 'lil-box';
        card.style.marginTop = '6px';
        const render = p => {
          const actions = p.status === 'pending'
            ? `<button type="button" class="lil-btn lil-btn--primary" data-act="accept">Accept</button> <button type="button" class="lil-btn" data-act="decline">Decline</button>`
            : (p.status === 'accepted' && p.kind !== 'new_character' ? `<button type="button" class="lil-btn" data-act="revert">Revert</button>` : '');
          card.innerHTML = `<h3>Proposal: ${esc(p.kind.replace('_', ' '))} · ${esc(p.character || '')}</h3>
            <p>${esc(p.summary || '')}</p><pre style="max-height:160px;overflow:auto">${esc(JSON.stringify(p.payload, null, 2))}</pre>
            <div class="lil-hero-row"><span class="lil-chip">${esc(p.status)}</span>${actions}</div>`;
        };
        const load = () => fetch('/api/ai/proposals/' + id).then(r => r.json()).then(render);
        card.addEventListener('click', async e => {
          const b = e.target.closest('[data-act]');
          if (!b) return;
          const res = await fetch(`/api/ai/proposals/${id}/${b.dataset.act}`, {method: 'POST'});
          const data = await res.json();
          if (!res.ok) window.Lilith.toast(data.error || 'Failed');
          load();
        });
        load();
        return card;
      }

      async function send(prompt) {
        if (busy || (!prompt && !image)) return;
        if (!settings || settings.disabled || (!settings.hasKey && !['qoder', 'opencode', 'codex'].includes(settings.provider))) { openSettings(); return; }
        busy = true;
        abort = new AbortController();
        $('lil-ai-stop').classList.remove('lil-hidden');
        addBubble('user', esc(prompt) + (image ? `<br><img src="${image.url}" style="max-width:220px;border-radius:6px">` : ''));
        const answer = addBubble('assistant', '<i>The assistant is thinking…</i>');
        const tools = document.createElement('div');
        tools.className = 'lil-ai-suggest';
        tools.style.justifyContent = 'flex-start';
        let text = '';
        const payload = {conversation_id: convId, prompt, character: charSel.value, image_id: image ? image.id : '', image_data: ''};
        setImage(null);
        try {
          const res = await fetch('/api/ai/chat', {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(payload), signal: abort.signal});
          const reader = res.body.getReader(), dec = new TextDecoder();
          let buf = '';
          for (;;) {
            const {value, done} = await reader.read();
            if (done) break;
            buf += dec.decode(value, {stream: true});
            const lines = buf.split('\n');
            buf = lines.pop();
            for (const line of lines) {
              if (!line.startsWith('data:')) continue;
              let ev;
              try { ev = JSON.parse(line.slice(5)); } catch (_) { continue; }
              if (ev.conversation_id) convId = ev.conversation_id;
              if (ev.type === 'delta') { text += ev.delta; answer.innerHTML = md(text); answer.appendChild(tools); }
              else if (ev.type === 'tool_call') {
                const pill = document.createElement('span');
                pill.className = 'lil-chip';
                pill.dataset.id = ev.tool_call.id;
                pill.textContent = (toolNames[ev.tool_call.function.name] || ev.tool_call.function.name) + '…';
                tools.appendChild(pill);
                if (!text) { answer.innerHTML = '<i>Getting data…</i>'; answer.appendChild(tools); }
              } else if (ev.type === 'tool_result') {
                const pill = tools.querySelector(`[data-id="${CSS.escape(ev.tool_result.tool_call_id)}"]`);
                if (pill) { pill.textContent = '✓ ' + (toolNames[ev.tool_result.name] || ev.tool_result.name); pill.style.color = '#56ccf2'; }
                if (ev.tool_result.name.startsWith('propose_')) {
                  try { const id = JSON.parse(ev.tool_result.content).proposal_id; if (id) answer.after(proposalCard(id)); } catch (_) { /* not a proposal */ }
                }
              } else if (ev.type === 'error') {
                answer.innerHTML = `<span style="color:var(--lil-danger)">${esc(ev.error)}</span>`;
              }
            }
          }
          if (!text && answer.textContent.includes('thinking')) answer.innerHTML = '<i>No answer.</i>';
        } catch (e) {
          if (e.name === 'AbortError') answer.insertAdjacentHTML('beforeend', '<br><i>Stopped.</i>');
          else answer.innerHTML = `<span style="color:var(--lil-danger)">${esc(e.message)}</span>`;
        } finally {
          busy = false; abort = null; $('lil-ai-stop').classList.add('lil-hidden');
          log.scrollTop = log.scrollHeight; loadQuota();
        }
      }
      let abort = null;
      $('lil-ai-stop').addEventListener('click', () => { if (abort) abort.abort(); });

      // Model quota (from the provider's rate-limit headers).
      function loadQuota() {
        fetch('/api/ai/quota').then(r => r.json()).then(d => {
          const q = d.quota, chip = $('lil-ai-quota');
          chip.classList.toggle('lil-hidden', !q);
          if (q) { chip.textContent = `${q.remaining}/${q.limit} left`; chip.title = 'Model quota' + (q.reset ? ` · resets in ${q.reset}` : ''); }
        }).catch(() => {});
      }
      loadQuota();

      // Watched characters: run results, deaths, chickens and kept drops
      // arrive as signals and show up as assistant messages.
      let signalRev = -1;
      const icons = {run: '✓', death: '☠', chicken: '🐔', error: '⚠', drop: '💎'};
      function pollSignals() {
        fetch('/api/ai/signals?since=' + Math.max(signalRev, 0)).then(r => r.json()).then(d => {
          if (signalRev >= 0) (d.signals || []).forEach(sg => addBubble('assistant', `<span class="lil-ai-signal is-${esc(sg.kind)}">${icons[sg.kind] || '•'} ${esc(sg.text)}</span>`));
          signalRev = d.revision || 0;
          if ((d.signals || []).length) log.scrollTop = log.scrollHeight;
        }).catch(() => {});
      }
      pollSignals();
      setInterval(pollSignals, 5000);

      // Screenshot attachment bar.
      function setImage(img) {
        image = img;
        $('lil-ai-attach').classList.toggle('lil-hidden', !img);
        if (img) $('lil-ai-attach-img').src = img.url;
      }
      $('lil-ai-attach-remove').addEventListener('click', () => setImage(null));

      // Drawers: history (conversations + action journal), help, settings.
      const drawer = $('lil-ai-drawer'), drawerBody = $('lil-ai-drawer-body');
      let drawerKind = '';
      function openDrawer(kind, title, node) {
        if (drawerKind === kind && !drawer.classList.contains('lil-hidden')) { closeDrawer(); return; }
        drawerKind = kind;
        $('lil-ai-drawer-title').textContent = title;
        drawerBody.replaceChildren(node);
        drawer.classList.remove('lil-hidden');
      }
      function closeDrawer() { drawer.classList.add('lil-hidden'); drawerKind = ''; }
      $('lil-ai-drawer-close').addEventListener('click', closeDrawer);


      $('lil-ai-form').addEventListener('submit', e => { e.preventDefault(); const t = $('lil-ai-text'); const p = t.value.trim(); t.value = ''; send(p); });
      log.addEventListener('click', e => { const b = e.target.closest('[data-ask]'); if (b) send(b.dataset.ask); });
      $('lil-ai-new').addEventListener('click', () => { convId = ''; log.innerHTML = ''; addBubble('assistant', '<i>New conversation.</i>'); });
      $('lil-ai-shot').addEventListener('click', async () => {
        const res = await fetch('/api/ai/screenshot?supervisor=' + encodeURIComponent(getSelected()), {method: 'POST'});
        const data = await res.json();
        if (!res.ok) { window.Lilith.toast(data.error || 'Screenshot failed'); return; }
        setImage(data);
      });
      $('lil-ai-history').addEventListener('click', () => {
        const box = document.createElement('div');
        box.innerHTML = `<div class="lil-tabs"><button type="button" class="lil-btn is-active" data-h="conv">Conversations</button><button type="button" class="lil-btn" data-h="journal">Action Journal</button></div>
          <input type="search" id="lil-ai-hsearch" placeholder="Search by title and text…" style="margin:8px 0">
          <select id="lil-ai-jfilter" class="lil-hidden" style="margin:8px 0"><option value="">All actions</option><option value="start">Start bots</option><option value="stop">Stop bots</option><option value="propose">Settings proposals</option><option value="screen">Screenshots</option></select>
          <div id="lil-ai-hlist"><i>Loading…</i></div>`;
        openDrawer('history', 'Conversation history', box);
        let tab = 'conv', convs = [], journal = [];
        const list = box.querySelector('#lil-ai-hlist');
        const render = () => {
          if (tab === 'conv') {
            const rows = convs;
            list.innerHTML = rows.length ? rows.map(c => `<button type="button" class="lil-ai-hrow" data-conv="${esc(c.id)}"><b>${esc(c.title)}</b><small>${esc(c.character || '')}${c.updated ? ' · ' + new Date(c.updated).toLocaleString() : ''}</small></button>`).join('')
              : '<p class="lil-hero-sub">No saved conversations.</p>';
          } else {
            const f = box.querySelector('#lil-ai-jfilter').value;
            const hit = j => !f || j.tool.includes(f) || (f === 'start' && /start/i.test(j.detail)) || (f === 'stop' && /stop/i.test(j.detail));
            const rows = journal.filter(hit);
            list.innerHTML = rows.length ? rows.slice().reverse().map(j => `<div class="lil-ai-hrow"><b>${esc(j.tool)}</b><small>${esc(new Date(j.time).toLocaleString())}</small><span>${esc(j.detail)}</span></div>`).join('')
              : '<p class="lil-hero-sub">No actions yet.</p>';
          }
        };
        box.addEventListener('click', async e => {
          const t = e.target.closest('[data-h]');
          if (t) {
            tab = t.dataset.h;
            box.querySelectorAll('[data-h]').forEach(x => x.classList.toggle('is-active', x === t));
            box.querySelector('#lil-ai-hsearch').classList.toggle('lil-hidden', tab !== 'conv');
            box.querySelector('#lil-ai-jfilter').classList.toggle('lil-hidden', tab !== 'journal');
            if (tab === 'journal') {
              list.innerHTML = '<i>Loading journal…</i>';
              journal = (await fetch('/api/ai/journal').then(r => r.json()).catch(() => [])) || [];
            }
            render();
            return;
          }
          const b = e.target.closest('[data-conv]');
          if (!b) return;
          const c = await fetch('/api/ai/conversations/' + b.dataset.conv).then(r => r.json());
          convId = c.id; log.innerHTML = '';
          (c.messages || []).filter(m => (m.role === 'user' || m.role === 'assistant') && typeof m.content === 'string' && m.content)
            .forEach(m => addBubble(m.role, m.role === 'user' ? esc(m.content) : md(m.content)));
          closeDrawer();
        });
        let qTimer = 0;
        box.querySelector('#lil-ai-hsearch').addEventListener('input', e => {
          clearTimeout(qTimer);
          qTimer = setTimeout(() => fetch('/api/ai/conversations?q=' + encodeURIComponent(e.target.value.trim())).then(r => r.json())
            .then(d => { convs = d || []; render(); }).catch(() => {}), 250);
        });
        box.querySelector('#lil-ai-jfilter').addEventListener('change', render);
        fetch('/api/ai/conversations').then(r => r.json()).then(d => { convs = d || []; render(); }).catch(() => { list.textContent = 'History unavailable.'; });
      });

      $('lil-ai-help').addEventListener('click', () => {
        const items = [
          ['bi-person-badge', 'Character', 'The assistant knows the selected character immediately: class, equipment, skills, routes, and thresholds.'],
          ['bi-journal-bookmark', 'Memory', '<code>remember: goal is Enigma</code> saves a note for this character that is considered in all their conversations.'],
          ['bi-book', 'Game Knowledge', 'Ask D2R questions and request tables: items, runewords and sockets, drop chances, breakpoints, monsters.'],
          ['bi-sliders', 'Settings', 'Ask to optimize a route or thresholds. Changes are proposed in a preview card and only applied with its button.'],
          ['bi-play-circle', 'Bot Control', '<code>start nikki</code>, <code>stop nikki</code>, <code>start all</code>, <code>stop all</code> run immediately without calling the model.'],
          ['bi-eye', 'Watching', '<code>watch nikki</code>, <code>watch all</code>, <code>unwatch nikki</code> report run results and drops in the chat.'],
          ['bi-camera', 'Screenshot', 'The Screenshot button captures the active game window and attaches it to your message.'],
          ['bi-clock-history', 'History', 'The clock button opens past conversations, search, and the action journal.'],
        ];
        const box = document.createElement('div');
        box.className = 'lil-ai-help';
        box.innerHTML = items.map(([icon, t, d]) => `<div><i class="bi ${icon}"></i><div><b>${t}</b><p>${d}</p></div></div>`).join('');
        openDrawer('help', 'Assistant capabilities', box);
      });

      // Settings dialog.
      const presets = {
        gemini: ['https://generativelanguage.googleapis.com/v1beta/openai', 'gemini-3.8-flash', 'Free key: aistudio.google.com/apikey'],
        openrouter: ['https://openrouter.ai/api/v1', 'openrouter/free', 'Key: openrouter.ai/keys'],
        openai: ['https://api.openai.com/v1', 'gpt-4o-mini', 'Paid API, billed to your OpenAI account.'],
        ollama: ['http://localhost:11434/v1', 'llama3', 'Runs on this machine; no key needed.'],
        litellm: ['http://localhost:4000/v1', '', 'Your OpenAI-compatible server.'],
        qoder: ['', '', 'Local Qoder CLI, no key. PowerShell: irm https://qoder.com/install.ps1 | iex — then: qodercli login'],
        opencode: ['', '', 'Local OpenCode CLI, no key. PowerShell: npm i -g opencode-ai — then: opencode auth login'],
        codex: ['', '', 'Local Codex via codex-acp, no key. PowerShell: npm install -g @agentclientprotocol/codex-acp — then: codex-acp login'],
      };
      const dlg = document.createElement('div');
      dlg.className = 'lil-ai-settings';
      dlg.innerHTML = `
        <div>
          <label>Provider <select id="lil-ai-provider">${Object.keys(presets).map(p => `<option value="${p}">${p}</option>`).join('')}</select></label>
          <label>API URL <input type="text" id="lil-ai-url"></label>
          <label>Model <input type="text" id="lil-ai-model"></label>
          <label>API key <input type="password" id="lil-ai-key" placeholder="leave empty to keep the saved key"></label>
          <p class="lil-hero-sub">The key is stored on this PC protected by Windows DPAPI and never returned to the browser. Changing the server URL clears the saved key.</p>
          <label><input type="checkbox" id="lil-ai-enabled"> Enabled</label>
          <p class="lil-hero-sub" id="lil-ai-note"></p><p id="lil-ai-test-result"></p>
        </div>
        <div class="lil-hero-row" style="margin-top:8px"><button type="button" class="lil-btn" id="lil-ai-test">Check connection</button><button type="button" class="lil-btn lil-btn--primary" id="lil-ai-save" style="margin-left:8px">Save</button></div>`;
      dlg.style.display = 'none';
      document.body.appendChild(dlg);
      const fill = () => {
        $('lil-ai-provider').value = settings?.provider || 'gemini';
        $('lil-ai-url').value = settings?.apiUrl || presets[$('lil-ai-provider').value][0];
        $('lil-ai-model').value = settings?.model || presets[$('lil-ai-provider').value][1];
        $('lil-ai-enabled').checked = !(settings?.disabled ?? true);
        $('lil-ai-note').textContent = presets[$('lil-ai-provider').value][2];
      };
      $('lil-ai-provider').addEventListener('change', () => {
        const p = presets[$('lil-ai-provider').value];
        $('lil-ai-url').value = p[0]; $('lil-ai-model').value = p[1]; $('lil-ai-note').textContent = p[2];
      });
      const save = () => window.Lilith.post('/api/ai/settings', {provider: $('lil-ai-provider').value, apiUrl: $('lil-ai-url').value.trim(),
        model: $('lil-ai-model').value.trim(), apiKey: $('lil-ai-key').value.trim(), disabled: !$('lil-ai-enabled').checked})
        .then(s => { settings = s; $('lil-ai-key').value = ''; loadSettings(); return s; });
      $('lil-ai-save').addEventListener('click', () => save().then(() => { window.Lilith.toast('Assistant settings saved.'); closeDrawer(); }).catch(e => window.Lilith.toast(e.message)));
      $('lil-ai-test').addEventListener('click', async () => {
        await save().catch(() => {});
        const r = await fetch('/api/ai/test-connection').then(x => x.json());
        $('lil-ai-test-result').textContent = r.ok ? `Connected: ${r.provider} · ${r.model}` : 'Failed: ' + r.error;
      });
      function openSettings() { fill(); dlg.style.display = ''; openDrawer('settings', 'AI connection settings', dlg); }
      document.querySelectorAll('a[href="/config#ai"]').forEach(a => a.addEventListener('click', e => { e.preventDefault(); openSettings(); }));
    },
  };
})();
