(() => {
  'use strict';

  const STORAGE_TOKEN = 'siyin_token';
  const STORAGE_THEME = 'siyin_theme';

  const TAB_TITLES = {
    studio: '语音合成',
    library: '作品库',
    bot: '接入 Bot',
    monitor: '性能监控',
    settings: '设置',
  };

  const BOT_TARGETS = {
    astrbot: {
      name: 'AstrBot',
      tagline: 'QQ / 微信 / TG 多平台机器人（OpenAI TTS / GPT-SoVITS）',
    },
    grok: {
      name: 'Grok Bot',
      tagline: '云电脑本机 CPU（24/7 免穿透）或远端 GPU + Tailscale / MCP',
    },
    muse: {
      name: 'Meta Muse',
      tagline: '云端安全虚拟机 AI Agent（SKILL.md + 远端 HTTP MCP）',
    },
    mcp: {
      name: 'Claude / Cursor',
      tagline: '本地 stdio 或远端 Streamable HTTP MCP 语音工具',
    },
    mobile: {
      name: '手机 / 远程设备',
      tagline: 'iOS / Android / 另一台电脑一键配对工作台',
    },
  };

  const ASTRBOT_RP_VOICE_ADDON = [
    '【发语音附加规则（不改动既有人设与文风）】',
    '1. 保持你原有的角色设定与文字回复不变，可继续保留 *动作* / （神态） 等旁白描写。',
    '2. 仅在需要发出语音时，只把角色真正开口说的口语台词送入语音合成，跳过 *动作*、括号旁白、Markdown 与 Emoji。',
    '3. 单条语音台词尽量控制在 1~3 句自然口语（约 15~120 字），善用逗号与省略号保留真实停顿感。',
  ].join('\n');

  const ASTRBOT_RP_REGEX = '(\\*[^*]*\\*|（[^）]*）|\\([^)]*\\)|【[^】]*】|\\[[^\\]]*\\]|`[^`]*`)';
  const CLOUD_CPU_INSTALL_CMD = 'curl -fsSL https://raw.githubusercontent.com/VOfficial404/Siyin-Next/main/scripts/setup-cloud-cpu.sh -o /tmp/setup-cloud-cpu.sh && bash /tmp/setup-cloud-cpu.sh --all';

  const THEME_ICONS = {
    auto: '<svg width="15" height="15" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="6" stroke="currentColor" stroke-width="1.5"/><path d="M8 2a6 6 0 0 1 0 12V2Z" fill="currentColor"/></svg>',
    light: '<svg width="15" height="15" viewBox="0 0 16 16" fill="none" aria-hidden="true"><circle cx="8" cy="8" r="3" stroke="currentColor" stroke-width="1.5"/><path d="M8 1.8v1.4M8 12.8v1.4M1.8 8h1.4M12.8 8h1.4M3.6 3.6l1 1M11.4 11.4l1 1M12.4 3.6l-1 1M4.6 11.4l-1 1" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/></svg>',
    dark: '<svg width="15" height="15" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M13.2 9.9A5.4 5.4 0 0 1 6.1 2.8a5.6 5.6 0 1 0 7.1 7.1Z" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"/></svg>',
  };

  const state = {
    token: '',
    theme: 'auto',
    tab: 'studio',
    status: null,
    voices: ['si'],
    tasks: [],
    tokens: [],
    network: null,
    upstream: null,
    pollTimer: null,
    noticeTimer: null,
    audioBlobURL: null,
    paramsInitialized: false,

    // Studio
    studioLang: 'auto',
    studioSR: 24000,
    studioBusy: false,

    // Library
    exportFormat: 'mp3',

    // Bot wizard
    botTarget: 'astrbot',
    botUseCase: 'everyday',
    botScope: 'current',
    botSubMode: 0,
    botTunnelURL: '',
    botMintedToken: '',
    botRevealKey: false,
  };

  const $ = (id) => document.getElementById(id);

  function escHtml(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function showNotice(msg, ms = 4500) {
    const bar = $('notice-bar');
    const txt = $('notice-text');
    if (!msg) {
      bar.hidden = true;
      return;
    }
    txt.textContent = msg;
    bar.hidden = false;
    if (state.noticeTimer) clearTimeout(state.noticeTimer);
    if (ms > 0) {
      state.noticeTimer = setTimeout(() => {
        bar.hidden = true;
      }, ms);
    }
  }

  async function copyText(text, label) {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.focus();
        ta.select();
        document.execCommand('copy');
        ta.remove();
      }
      showNotice('已复制' + (label ? ' ' + label : ''));
    } catch (e) {
      showNotice('复制失败，请手动选中复制');
    }
  }

  function downloadBlob(blob, filename) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1500);
  }

  function setAudioSource(blob, title, subtitle, downloadName) {
    if (state.audioBlobURL) {
      URL.revokeObjectURL(state.audioBlobURL);
      state.audioBlobURL = null;
    }
    const url = URL.createObjectURL(blob);
    state.audioBlobURL = url;
    const player = $('audio-player');
    player.src = url;
    $('dock-title').textContent = title || '语音试听';
    $('dock-sub').textContent = subtitle || '';
    const dl = $('dock-download');
    dl.href = url;
    dl.download = downloadName || 'siyin.mp3';
    dl.hidden = false;
    player.play().catch(() => {});
  }

  /* ===== Theme ===== */
  function applyTheme(mode) {
    if (!['auto', 'light', 'dark'].includes(mode)) mode = 'auto';
    state.theme = mode;
    document.documentElement.setAttribute('data-theme', mode);
    try {
      localStorage.setItem(STORAGE_THEME, mode);
    } catch (_) {}

    const btn = $('topbar-theme-btn');
    if (btn) {
      btn.innerHTML = THEME_ICONS[mode];
      const names = { auto: '跟随系统', light: '浅色主题', dark: '深色主题' };
      btn.title = '当前外观：' + names[mode] + '（点击切换）';
    }
    document.querySelectorAll('#settings-theme-seg .seg-btn').forEach((b) => {
      b.classList.toggle('is-active', b.dataset.val === mode);
    });
  }

  /* ===== API Layer ===== */
  async function apiFetch(path, opts = {}) {
    const headers = Object.assign({}, opts.headers || {});
    if (state.token) {
      headers['Authorization'] = 'Bearer ' + state.token;
    }
    if (opts.json !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const res = await fetch(path, {
      method: opts.method || 'GET',
      headers,
      body: opts.json !== undefined ? JSON.stringify(opts.json) : opts.body,
    });
    if (res.status === 401 && !opts.skipAuthRedirect) {
      handleLogout('登录凭证已失效或被吊销，请重新输入 Token。');
      throw new Error('HTTP 401: 登录凭证无效');
    }
    return res;
  }

  async function apiJSON(path, opts = {}) {
    const res = await apiFetch(path, opts);
    const text = await res.text();
    let data = null;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch (_) {
        data = { raw: text };
      }
    }
    if (!res.ok) {
      const msg = (data && data.error) ? data.error : ('HTTP ' + res.status);
      throw new Error(msg);
    }
    return data;
  }

  /* ===== Auth Flow ===== */
  function showLogin(errMsg) {
    stopPolling();
    $('app-shell').hidden = true;
    $('login-view').hidden = false;
    const errEl = $('login-error');
    if (errMsg) {
      errEl.textContent = errMsg;
      errEl.hidden = false;
    } else {
      errEl.hidden = true;
    }
    setTimeout(() => $('login-token').focus(), 40);
  }

  function handleLogout(reason) {
    state.token = '';
    state.status = null;
    state.tasks = [];
    state.tokens = [];
    state.botMintedToken = '';
    state.paramsInitialized = false;
    try {
      localStorage.removeItem(STORAGE_TOKEN);
    } catch (_) {}
    if (state.audioBlobURL) {
      URL.revokeObjectURL(state.audioBlobURL);
      state.audioBlobURL = null;
    }
    $('audio-player').removeAttribute('src');
    $('dock-download').hidden = true;
    showLogin(reason || '');
  }

  async function verifyAndEnter(token) {
    const clean = (token || '').trim();
    if (!clean) {
      showLogin('请输入有效的访问令牌。');
      return;
    }
    const btn = $('login-submit');
    btn.disabled = true;
    btn.textContent = '正在验证…';
    $('login-error').hidden = true;

    const prevToken = state.token;
    state.token = clean;
    try {
      const st = await apiJSON('/api/v1/status', { skipAuthRedirect: true });
      try {
        localStorage.setItem(STORAGE_TOKEN, clean);
      } catch (_) {}
      state.status = st;
      $('login-view').hidden = true;
      $('app-shell').hidden = false;
      $('login-token').value = '';
      renderStatus();
      await Promise.allSettled([
        fetchVoices(),
        fetchTasks(),
        st.can_admin ? fetchTokens() : Promise.resolve(),
        st.can_admin ? fetchNetwork() : Promise.resolve(),
      ]);
      renderBotGuide();
      startPolling();
    } catch (e) {
      state.token = prevToken;
      showLogin('验证失败：' + e.message);
    } finally {
      btn.disabled = false;
      btn.textContent = '验证并进入控制台';
    }
  }

  /* ===== Polling & Data Fetching ===== */
  function startPolling() {
    stopPolling();
    state.pollTimer = setInterval(() => {
      if (document.hidden || !state.token) return;
      refreshCycle();
    }, 3000);
  }

  function stopPolling() {
    if (state.pollTimer) {
      clearInterval(state.pollTimer);
      state.pollTimer = null;
    }
  }

  async function refreshCycle() {
    try {
      const st = await apiJSON('/api/v1/status');
      state.status = st;
      renderStatus();
      const hasActive = state.tasks.some((t) => t.state === 'queued' || t.state === 'running');
      if (state.tab === 'library' || hasActive || st.current) {
        await fetchTasks();
      }
    } catch (_) {
      // 401 handled inside apiFetch; transient network errors reflect on status dot
      if (state.token) {
        $('status-dot').className = 'status-dot dot-err';
        $('status-label').textContent = '连接中断';
      }
    }
  }

  async function fetchVoices() {
    try {
      const res = await apiJSON('/v1/voices');
      const names = (res && Array.isArray(res.voices))
        ? res.voices.map((v) => v.name).filter(Boolean)
        : ['si'];
      state.voices = names.length ? names : ['si'];
      renderVoiceSelectors(res && res.default);
    } catch (_) {}
  }

  async function fetchTasks() {
    try {
      const res = await apiJSON('/api/v1/tasks?limit=100');
      state.tasks = (res && Array.isArray(res.tasks)) ? res.tasks : [];
      renderLibrary();
    } catch (_) {}
  }

  async function fetchTokens() {
    if (!state.status || !state.status.can_admin) return;
    try {
      const res = await apiJSON('/api/v1/admin/tokens');
      state.tokens = (res && Array.isArray(res.tokens)) ? res.tokens : [];
      renderTokens();
    } catch (_) {}
  }

  async function fetchNetwork() {
    if (!state.status || !state.status.can_admin) return;
    try {
      state.network = await apiJSON('/api/v1/admin/network');
      renderBotNetworkBox();
    } catch (_) {}
  }

  /* ===== Navigation ===== */
  function switchTab(tab) {
    if (!TAB_TITLES[tab]) tab = 'studio';
    state.tab = tab;
    $('page-title').textContent = TAB_TITLES[tab];

    document.querySelectorAll('.nav-item').forEach((btn) => {
      const active = btn.dataset.tab === tab;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', String(active));
    });

    Object.keys(TAB_TITLES).forEach((k) => {
      const el = $('tab-' + k);
      if (el) el.hidden = k !== tab;
    });

    if (tab === 'library') fetchTasks();
    if (tab === 'bot') {
      fetchNetwork();
      renderBotNetworkBox();
      renderBotGuide();
    }
    if (tab === 'monitor') renderMonitor();
    if (tab === 'settings') {
      fetchTokens();
      renderUpdateCard();
    }
  }

  /* ===== Render: Topbar & Shared Status ===== */
  function renderStatus() {
    const st = state.status;
    if (!st) return;

    const dot = $('status-dot');
    const lbl = $('status-label');
    if (st.engine_ok) {
      dot.className = 'status-dot dot-ok';
      lbl.textContent = '引擎已就绪';
    } else if (st.starting) {
      dot.className = 'status-dot dot-warn';
      lbl.textContent = '正在加载模型…';
    } else if (st.runtime_ready) {
      dot.className = 'status-dot dot-warn';
      lbl.textContent = '引擎待启动';
    } else {
      dot.className = 'status-dot dot-err';
      lbl.textContent = '引擎未就绪';
    }

    const roleEl = $('role-badge');
    if (st.can_admin) {
      roleEl.textContent = '管理员';
      roleEl.classList.add('is-admin');
    } else {
      roleEl.textContent = '只读客户端';
      roleEl.classList.remove('is-admin');
    }

    document.querySelectorAll('.admin-only').forEach((el) => {
      el.hidden = !st.can_admin;
    });
    $('mon-admin-actions').hidden = !st.can_admin;
    $('bot-mint-key').hidden = !st.can_admin;
    $('bot-readonly-hint').hidden = !!st.can_admin;

    // Subtle topbar update badge
    const upd = st.app_update || {};
    const updPill = $('topbar-update-pill');
    if (upd.has_update && !upd.ignored && upd.latest_version) {
      $('topbar-update-text').textContent = '新版本 ' + upd.latest_version;
      updPill.hidden = false;
    } else {
      updPill.hidden = true;
    }

    // Queue pause button & hot banner
    $('library-pause-btn').textContent = st.paused ? '恢复队列' : '暂停队列';
    $('library-hot-banner').hidden = !st.hot;

    // Populate default synthesis params once
    if (!state.paramsInitialized) {
      state.paramsInitialized = true;
      if (st.speed) {
        $('studio-speed').value = st.speed.toFixed(2);
        $('studio-speed-val').textContent = st.speed.toFixed(2) + 'x';
        $('param-speed').value = st.speed.toFixed(2);
      }
      if (st.sample_rate === 48000 || st.sample_rate === 24000) {
        state.studioSR = st.sample_rate;
        document.querySelectorAll('#studio-sr-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', Number(b.dataset.val) === state.studioSR);
        });
      }
      if (st.formats && Array.isArray(st.formats) && !st.formats.includes('mp3')) {
        state.exportFormat = 'wav';
        document.querySelectorAll('#library-format-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', b.dataset.val === 'wav');
        });
      }
    }

    renderMonitor();
    renderUpdateCard();
    renderBotNetworkBox();
  }

  function renderVoiceSelectors(defaultVoice) {
    const def = defaultVoice || (state.status && state.status.voice) || state.voices[0] || 'si';
    ['studio-voice', 'param-voice'].forEach((id) => {
      const sel = $(id);
      if (!sel) return;
      const prev = sel.value;
      sel.innerHTML = '';
      state.voices.forEach((v) => {
        const opt = document.createElement('option');
        opt.value = v;
        opt.textContent = v;
        sel.appendChild(opt);
      });
      sel.value = state.voices.includes(prev) ? prev : (state.voices.includes(def) ? def : state.voices[0]);
    });
    updateStudioVoiceHeading();
  }

  function updateStudioVoiceHeading() {
    const v = $('studio-voice').value || 'si';
    $('studio-voice-heading').textContent = '祀 · ' + v;
  }

  /* ===== Studio ===== */
  function updateStudioCounter() {
    const txt = $('studio-text').value.trim();
    const n = Array.from(txt).length;
    const est = (n / 4.5).toFixed(1);
    $('studio-counter').textContent = `${n} 字 · 预计 ${est} 秒 · Ctrl+Enter 试听`;
  }

  async function studioPreview() {
    const text = $('studio-text').value.trim();
    if (!text) {
      showNotice('请先输入要试听的文字');
      return;
    }
    if (state.studioBusy) return;
    state.studioBusy = true;
    const btn = $('studio-preview-btn');
    btn.disabled = true;
    btn.textContent = '合成试听中…';

    const voice = $('studio-voice').value || 'si';
    const speed = parseFloat($('studio-speed').value) || 0.88;
    const postprocess = $('studio-postprocess').checked;
    const supportsMP3 = !state.status || !Array.isArray(state.status.formats) || state.status.formats.includes('mp3');
    const format = supportsMP3 ? 'mp3' : 'wav';

    try {
      const res = await apiFetch('/v1/audio/speech', {
        method: 'POST',
        json: {
          model: 'siyin-v5turbo',
          input: text,
          voice,
          response_format: format,
          speed,
          sample_rate: state.studioSR,
          text_lang: state.studioLang,
          postprocess,
        },
      });
      if (!res.ok) {
        const errTxt = await res.text();
        let msg = 'HTTP ' + res.status;
        try {
          const j = JSON.parse(errTxt);
          if (j && j.error) msg = j.error;
        } catch (_) {}
        throw new Error(msg);
      }
      const blob = await res.blob();
      const secs = res.headers.get('X-Audio-Seconds') || '';
      const title = $('studio-title').value.trim() || text.slice(0, 18);
      const sub = `${voice} · ${speed.toFixed(2)}x · ${format.toUpperCase()}${secs ? ' · ' + secs + 's' : ''}`;
      setAudioSource(blob, title, sub, `siyin_${voice}.${format}`);
      showNotice('试听音频已就绪');
    } catch (e) {
      showNotice('实时试听失败：' + e.message);
    } finally {
      state.studioBusy = false;
      btn.disabled = false;
      btn.textContent = '实时试听';
    }
  }

  async function studioSubmitTask() {
    const text = $('studio-text').value.trim();
    if (!text) {
      showNotice('请先输入要合成的文字');
      return;
    }
    const btn = $('studio-submit-btn');
    btn.disabled = true;
    try {
      const task = await apiJSON('/api/v1/tasks', {
        method: 'POST',
        json: {
          text,
          title: $('studio-title').value.trim(),
          voice: $('studio-voice').value || 'si',
          speed: parseFloat($('studio-speed').value) || 0.88,
          sr: state.studioSR,
          text_lang: state.studioLang,
          postprocess: $('studio-postprocess').checked,
        },
      });
      showNotice(`已加入合成队列：${task.title || task.id}`);
      await fetchTasks();
    } catch (e) {
      showNotice('提交队列失败：' + e.message);
    } finally {
      btn.disabled = false;
    }
  }

  /* ===== Library ===== */
  function taskStateMeta(st) {
    switch (st) {
      case 'done': return { label: '已完成', cls: 'state-done' };
      case 'running': return { label: '合成中', cls: 'state-running' };
      case 'queued': return { label: '排队中', cls: 'state-queued' };
      case 'cancelled': return { label: '已取消', cls: 'state-cancelled' };
      default: return { label: '失败', cls: 'state-error' };
    }
  }

  function renderLibrary() {
    const badge = $('nav-tasks-badge');
    const activeCount = state.tasks.filter((t) => t.state === 'queued' || t.state === 'running').length;
    if (activeCount > 0) {
      badge.textContent = String(activeCount);
      badge.hidden = false;
    } else if (state.tasks.length > 0) {
      badge.textContent = String(state.tasks.length);
      badge.hidden = false;
    } else {
      badge.hidden = true;
    }

    const wrap = $('library-list');
    if (!state.tasks.length) {
      wrap.innerHTML = `
        <div class="empty-state">
          <div class="panel-title">还没有合成作品</div>
          <p class="muted-sm">在「语音合成」输入文字并点击「加入队列合成」，成品会自动保存在此处供试听与多格式导出。</p>
          <button type="button" class="btn btn-primary btn-sm" data-empty-goto="studio">前往语音合成</button>
        </div>`;
      return;
    }

    const fmtLabel = state.exportFormat.toUpperCase();
    wrap.innerHTML = state.tasks.map((t) => {
      const m = taskStateMeta(t.state);
      const dur = t.duration ? `${t.duration.toFixed(1)}s` : '';
      const prog = (t.state === 'running' || t.state === 'queued') && t.total > 0
        ? `进度 ${t.done}/${t.total}`
        : '';
      const metaParts = [
        t.voice || 'si',
        `${(t.speed || 0.88).toFixed(2)}x`,
        `${Math.round((t.sr || 24000) / 1000)}kHz`,
        dur,
        prog,
      ].filter(Boolean).join(' · ');

      let actions = '';
      if (t.state === 'done') {
        actions = `
          <button type="button" class="btn btn-primary btn-sm" data-act="play" data-id="${escHtml(t.id)}">播放</button>
          <button type="button" class="btn btn-sm" data-act="export" data-id="${escHtml(t.id)}">导出 ${escHtml(fmtLabel)}</button>
          <button type="button" class="btn btn-ghost btn-sm" data-act="delete" data-id="${escHtml(t.id)}">删除</button>
        `;
      } else if (t.state === 'queued' || t.state === 'running') {
        actions = `
          <button type="button" class="btn btn-sm" data-act="cancel" data-id="${escHtml(t.id)}">取消</button>
        `;
      } else {
        actions = `
          <button type="button" class="btn btn-sm" data-act="retry" data-id="${escHtml(t.id)}">重试</button>
          <button type="button" class="btn btn-ghost btn-sm" data-act="delete" data-id="${escHtml(t.id)}">删除</button>
        `;
      }

      return `
        <div class="task-row">
          <div class="task-info">
            <div class="task-title-line">
              <span class="state-pill ${m.cls}">${m.label}</span>
              <span class="task-title">${escHtml(t.title || t.id)}</span>
            </div>
            <div class="muted-xs tabular">${escHtml(metaParts)}</div>
            ${t.error ? `<div class="muted-xs text-danger">${escHtml(t.error)}</div>` : ''}
          </div>
          <div class="btn-group">${actions}</div>
        </div>`;
    }).join('');
  }

  async function handleTaskAction(act, id) {
    const task = state.tasks.find((t) => t.id === id);
    try {
      if (act === 'play') {
        showNotice('正在加载音频…', 2000);
        const res = await apiFetch(`/api/v1/tasks/${encodeURIComponent(id)}/audio/master.wav`);
        if (!res.ok) throw new Error('HTTP ' + res.status);
        const blob = await res.blob();
        setAudioSource(
          blob,
          (task && task.title) || id,
          `${(task && task.voice) || 'si'} · WAV${task && task.duration ? ' · ' + task.duration.toFixed(1) + 's' : ''}`,
          `${(task && task.title) || id}.wav`
        );
        showNotice('');
      } else if (act === 'export') {
        showNotice(`正在导出 ${state.exportFormat.toUpperCase()}…`, 3000);
        const exp = await apiJSON(`/api/v1/tasks/${encodeURIComponent(id)}/export`, {
          method: 'POST',
          json: { format: state.exportFormat },
        });
        const audioRes = await apiFetch(exp.url);
        if (!audioRes.ok) throw new Error('下载失败 HTTP ' + audioRes.status);
        const blob = await audioRes.blob();
        downloadBlob(blob, exp.file || `${id}.${state.exportFormat}`);
        showNotice(`已开始下载 ${exp.file}`);
      } else if (act === 'cancel') {
        await apiJSON(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`, { method: 'POST' });
        showNotice('已取消任务');
        await fetchTasks();
      } else if (act === 'retry') {
        await apiJSON(`/api/v1/tasks/${encodeURIComponent(id)}/retry`, { method: 'POST' });
        showNotice('已重新加入合成队列');
        await fetchTasks();
      } else if (act === 'delete') {
        await apiJSON(`/api/v1/tasks/${encodeURIComponent(id)}`, { method: 'DELETE' });
        showNotice('已删除作品');
        await fetchTasks();
      }
    } catch (e) {
      showNotice('操作失败：' + e.message);
    }
  }

  /* ===== Bot & RP Wizard ===== */
  function isTailscaleIP(addr) {
    const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec((addr || '').trim());
    if (!m) return false;
    const a = Number(m[1]), b = Number(m[2]);
    return a === 100 && b >= 64 && b <= 127;
  }

  function detectTailscaleIP() {
    const ips = (state.status && state.status.lan_ips) || [];
    for (const info of ips) {
      if (isTailscaleIP(info.address) || (info.interface || '').toLowerCase().includes('tailscale')) {
        return info;
      }
    }
    return null;
  }

  function detectPrivateLANIP() {
    const ips = (state.status && state.status.lan_ips) || [];
    for (const info of ips) {
      if (!isTailscaleIP(info.address)) return info;
    }
    return ips[0] || null;
  }

  function effectiveBotBaseURL() {
    const lanPort = (state.network && state.network.port) || (state.status && state.status.lan_port) || 9890;
    if (state.botScope === 'lan') {
      const priv = detectPrivateLANIP();
      if (priv && priv.address) return `http://${priv.address}:${lanPort}`;
      return `http://<服务端局域网IP>:${lanPort}`;
    }
    if (state.botScope === 'tunnel') {
      const custom = (state.botTunnelURL || '').trim().replace(/\/+$/, '');
      if (custom) return custom;
      const ts = detectTailscaleIP();
      if (ts && ts.address) return `http://${ts.address}:${lanPort}`;
      return 'https://<你的隧道域名或Tailscale地址>';
    }
    return window.location.origin;
  }

  function effectiveBotToken() {
    return (state.botMintedToken || state.token || '<请先签发调用Key>').trim();
  }

  function maskToken(tok) {
    if (state.botRevealKey || !tok || tok.startsWith('<') || tok.length <= 14) {
      return tok;
    }
    return tok.slice(0, 10) + '••••••••' + tok.slice(-4);
  }

  function buildSkillMarkdown(agentName, roleplay, masked) {
    const base = effectiveBotBaseURL();
    const tok = masked ? maskToken(effectiveBotToken()) : effectiveBotToken();
    if (roleplay) {
      return [
        '---',
        'name: siyin-voice-addon',
        'description: 纯发语音附加技能（不改原有人设与剧情）：配合你已有的 RP Prompt / Skill / MCP 使用，仅在需要发语音条时剥离 *动作*/（旁白）、按情绪选语速并以「祀 (si)」音色合成 MP3 发送。',
        '---',
        '',
        `# 祀音 (Siyin-Next) 纯发语音附加技能（${agentName} · RP 共存版）`,
        '',
        '> **非侵入式外挂**：本技能不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时负责把角色口语台词转成 MP3 发送。',
        '',
        '触发发语音条时，仅需遵守以下语音辅助规范：',
        '',
        '1. **只朗读口语台词（台词与动作分离）**：保留你原有 RP 输出中的 `*动作*`、`（旁白）` 等描写，但传给 TTS 的 `input` **只能包含角色真正说出口的台词**，务必先跳过星号动作、括号旁白、Markdown 符号与 Emoji。',
        '2. **短句自然节奏**：单条语音台词控制在 15~120 字（1~3 句），用中文逗号、省略号和语气词保留真实停顿感。',
        '3. **可选：按情绪微调语速 (`speed`)**：',
        '   - 低语 / 认真 / 安慰：`0.82`',
        '   - 日常自然对话（祀默认推荐）：`0.88`',
        '   - 开心 / 撒娇 / 俏皮：`0.95`',
        '4. **在终端合成 MP3 语音条并发送**：',
        '',
        '```bash',
        `curl -sS -X POST "${base}/v1/audio/speech" \\`,
        `  -H "Authorization: Bearer ${tok}" \\`,
        '  -H "Content-Type: application/json" \\',
        '  -d \'{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"只填角色开口说的话，不要带动作括号"}\' \\',
        '  -o /tmp/siyin_rp_voice.mp3',
        '```',
        '',
        '5. 若使用 MCP，调用 `tts_speak(text="纯口语台词", format="mp3", speed_factor=0.88, return_audio=true)` 或用返回的 `audio_url` 拉取音频。',
        '6. 检查音频文件非空后作为语音消息发回聊天，切勿在回复中泄露 API Key。',
      ].join('\n');
    }
    return [
      '---',
      'name: siyin-voice',
      'description: 使用「祀音 (Siyin-Next)」GPT-SoVITS v5turbo 引擎以「祀 (si)」音色合成中文/中英混合语音消息。',
      '---',
      '',
      `# 祀音 (Siyin-Next) 语音合成技能（${agentName}）`,
      '',
      '当用户要求“用祀的声音说”、“发一条语音消息”或朗读回复时，按以下步骤生成音频并作为语音附件发送：',
      '',
      '1. 将要朗读的文本精简为自然口语（单次不超过 500 字，去掉 Markdown 符号）。',
      '2. 在终端执行以下命令合成 MP3 语音文件：',
      '',
      '```bash',
      `curl -sS -X POST "${base}/v1/audio/speech" \\`,
      `  -H "Authorization: Bearer ${tok}" \\`,
      '  -H "Content-Type: application/json" \\',
      '  -d \'{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里填入要合成的中文或中英混合文本"}\' \\',
      '  -o /tmp/siyin_voice.mp3',
      '```',
      '',
      '3. 检查 `/tmp/siyin_voice.mp3` 文件非空后，直接作为语音消息/音频文件发回聊天。',
      `4. 若连接失败，先执行 \`curl -sS -H "Authorization: Bearer ${tok}" "${base}/v1/health"\` 确认服务与隧道在线。`,
    ].join('\n');
  }

  function buildGrokLocalCPUSkillMarkdown(roleplay) {
    if (roleplay) {
      return [
        '---',
        'name: siyin-voice-addon-cpu',
        'description: Grok Bot 云电脑本机 CPU 纯发语音附加技能（24/7 免穿透，不改原有人设与剧情）：直连本机 127.0.0.1:9881，仅在需要发语音条时剥离 *动作*/（旁白）并以「祀 (si)」音色合成 MP3 发送。',
        '---',
        '',
        '# 祀音 (Siyin-Next) 云电脑本机 CPU 纯发语音附加技能（Grok Bot · RP 共存版）',
        '',
        '> **非侵入式外挂**：本技能不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时负责把角色口语台词转成 MP3 发送；直连运行在 Grok Bot 自身 Linux 云电脑内的 Siyin-Next CPU 服务（`http://127.0.0.1:9881`），无需公网隧道或 Tailscale，24/7 常驻不掉线。',
        '',
        '1. **只朗读口语台词（台词与动作分离）**：保留你原有 RP 输出中的 `*动作*`、`（旁白）` 等描写，但传给 TTS 的 `input` **只能包含角色真正说出口的台词**，务必先跳过星号动作、括号旁白、Markdown 符号与 Emoji。',
        '2. **短句适配 CPU 推理速度**：CPU 模式下 5 秒语音约需 15~40 秒，单条语音台词建议控制在 15~80 字（1~2 句），并务必带上 `--max-time 180` 防止超时。',
        '3. **可选：按情绪微调语速 (`speed`)**：',
        '   - 低语 / 认真 / 安慰：`0.82`',
        '   - 日常自然对话（祀默认推荐）：`0.88`',
        '   - 开心 / 撒娇 / 俏皮：`0.95`',
        '4. **在云电脑本机终端合成 MP3 语音条并发送**：',
        '',
        '```bash',
        'TOKEN="${SIYIN_API_KEY:-${SIYIN_TOKEN:-$(cat "$HOME/.local/share/siyin-next/.bot_token" 2>/dev/null || echo \'<填入云电脑启动时打印的Token>\')}}"',
        'curl -sS --max-time 180 -X POST "http://127.0.0.1:9881/v1/audio/speech" \\',
        '  -H "Authorization: Bearer ${TOKEN}" \\',
        '  -H "Content-Type: application/json" \\',
        '  -d \'{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"只填角色开口说的话，不要带动作括号"}\' \\',
        '  -o /tmp/siyin_rp_voice.mp3',
        '```',
        '',
        '5. 检查 `/tmp/siyin_rp_voice.mp3` 非空后直接作为语音消息发回聊天，切勿在回复中泄露 Token。',
        '6. 若本机服务未启动，先执行 `curl -sS "http://127.0.0.1:9881/v1/health"` 或重新运行 `bash scripts/setup-cloud-cpu.sh`。',
      ].join('\n');
    }
    return [
      '---',
      'name: siyin-voice-cpu',
      'description: Grok Bot 云电脑本机 CPU 语音技能（24/7 免穿透）：直连本机 127.0.0.1:9881 以「祀 (si)」音色合成中文/中英混合语音消息。',
      '---',
      '',
      '# 祀音 (Siyin-Next) 云电脑本机 CPU 语音技能（Grok Bot）',
      '',
      '本技能直连运行在 Grok Bot 自身 Linux 云电脑内的 Siyin-Next CPU 服务（`http://127.0.0.1:9881`），无需公网隧道或 Tailscale，24/7 常驻不掉线。',
      '',
      '1. 将要朗读的文本精简为自然口语（CPU 模式 5 秒语音约 15~40 秒，建议单次不超过 120 字，去掉 Markdown 符号）。',
      '2. 在云电脑本机终端执行以下命令合成 MP3 语音文件（务必保留 `--max-time 180`）：',
      '',
      '```bash',
      'TOKEN="${SIYIN_API_KEY:-${SIYIN_TOKEN:-$(cat "$HOME/.local/share/siyin-next/.bot_token" 2>/dev/null || echo \'<填入云电脑启动时打印的Token>\')}}"',
      'curl -sS --max-time 180 -X POST "http://127.0.0.1:9881/v1/audio/speech" \\',
      '  -H "Authorization: Bearer ${TOKEN}" \\',
      '  -H "Content-Type: application/json" \\',
      '  -d \'{"model":"siyin-v5turbo","voice":"si","response_format":"mp3","speed":0.88,"input":"这里填入要合成的中文或中英混合文本"}\' \\',
      '  -o /tmp/siyin_voice.mp3',
      '```',
      '',
      '3. 检查 `/tmp/siyin_voice.mp3` 文件非空后，直接作为语音消息/音频附件发回聊天。',
      '4. 若连接失败，先执行 `curl -sS "http://127.0.0.1:9881/v1/health"` 检查云电脑本机祀音服务状态，必要时重新运行 `bash scripts/setup-cloud-cpu.sh`。',
    ].join('\n');
  }

  function buildMCPJSON(masked) {
    const base = effectiveBotBaseURL();
    const tok = masked ? maskToken(effectiveBotToken()) : effectiveBotToken();
    return JSON.stringify({
      mcpServers: {
        'gsv-tts': {
          type: 'http',
          url: base + '/mcp',
          headers: {
            Authorization: 'Bearer ' + tok,
          },
        },
      },
    }, null, 2);
  }

  function buildConnectCode() {
    const params = new URLSearchParams();
    params.set('name', 'siyin-server');
    params.set('url', effectiveBotBaseURL());
    params.set('token', effectiveBotToken());
    return 'siyin://connect?' + params.toString();
  }

  function renderBotNetworkBox() {
    $('bot-current-origin').textContent = window.location.origin;
    $('bot-scope-current').hidden = state.botScope !== 'current';
    $('bot-scope-lan').hidden = state.botScope !== 'lan';
    $('bot-scope-tunnel').hidden = state.botScope !== 'tunnel';

    const canAdmin = !!(state.status && state.status.can_admin);
    $('bot-lan-admin-controls').hidden = !canAdmin;

    const net = state.network;
    const lanPort = (net && net.port) || (state.status && state.status.lan_port) || 9890;
    if (!$('bot-lan-port').matches(':focus')) {
      $('bot-lan-port').value = String(lanPort);
    }
    if (net && net.enabled && net.listening) {
      $('bot-lan-status').textContent = `局域网已监听 :${net.port}`;
      $('bot-lan-status').className = 'muted-sm text-success';
      $('bot-lan-toggle').textContent = '关闭局域网';
    } else if (state.status && state.status.lan_enabled) {
      $('bot-lan-status').textContent = `局域网端口 :${lanPort}`;
      $('bot-lan-status').className = 'muted-sm text-success';
      $('bot-lan-toggle').textContent = '关闭局域网';
    } else {
      $('bot-lan-status').textContent = '局域网独立入口未开启（若通过 Docker 端口映射可直接用当前服务地址）';
      $('bot-lan-status').className = 'muted-sm text-warn';
      $('bot-lan-toggle').textContent = '开启局域网';
    }

    const priv = detectPrivateLANIP();
    $('bot-lan-ip-info').textContent = priv
      ? `检测到局域网 IP：${priv.address}（${priv.interface}）`
      : '未检测到宿主机局域网 IP，可直接填写宿主机局域网地址。';

    const ts = detectTailscaleIP();
    const tsRow = $('bot-tailscale-row');
    if (ts && ts.address) {
      tsRow.hidden = false;
      $('bot-tailscale-label').textContent = `检测到 Tailscale：${ts.address}`;
    } else {
      tsRow.hidden = true;
    }

    $('bot-tunnel-cf-cmd').textContent = `cloudflared tunnel --url ${window.location.origin}`;
    $('bot-key-preview').textContent = maskToken(effectiveBotToken());
    $('bot-reveal-key').textContent = state.botRevealKey ? '隐藏明文' : '显示明文';
    $('bot-mint-key').textContent = `为 ${BOT_TARGETS[state.botTarget].name} 生成专属只读 Key`;
  }

  function kvRowHTML(label, displayVal, copyId) {
    return `
      <div class="kv-row">
        <div class="kv-main">
          <div class="muted-xs">${escHtml(label)}</div>
          <div class="kv-val">${escHtml(displayVal)}</div>
        </div>
        <button type="button" class="btn btn-ghost btn-sm" data-bot-copy="${escHtml(copyId)}">复制</button>
      </div>`;
  }

  function renderBotGuide() {
    const t = state.botTarget;
    const rp = state.botUseCase === 'roleplay';
    const meta = BOT_TARGETS[t];
    $('bot-usecase-seg').hidden = t === 'mobile';
    $('bot-guide-title').textContent = (t !== 'mobile' && rp)
      ? `${meta.name} · 角色扮演 (RP) 语音配置`
      : `${meta.name} 接入配置`;
    $('bot-guide-tagline').textContent = meta.tagline;

    renderBotNetworkBox();

    const base = effectiveBotBaseURL();
    const tokDisplay = maskToken(effectiveBotToken());
    const body = $('bot-guide-body');

    if (t === 'astrbot') {
      const subTabs = `
        <div class="segmented" data-bot-subseg="1">
          <button type="button" data-sub="0" class="seg-btn ${state.botSubMode === 0 ? 'is-active' : ''}">OpenAI TTS（推荐）</button>
          <button type="button" data-sub="1" class="seg-btn ${state.botSubMode === 1 ? 'is-active' : ''}">GPT-SoVITS / 插件</button>
        </div>`;

      const mainCfg = state.botSubMode === 0
        ? `
          <p class="muted-sm">打开 AstrBot WebUI →「配置」→「服务提供商」→「TTS」→ 新增「OpenAI TTS」（或 Universal TTS 插件）：</p>
          ${kvRowHTML('API Base URL', base + '/v1', 'astr-openai-url')}
          ${kvRowHTML('API Key', tokDisplay, 'bot-key')}
          ${kvRowHTML('Model / Voice / Format', 'Model: siyin-v5turbo · Voice: si · Format: mp3（无 FFmpeg 时选 wav）', 'astr-params')}`
        : `
          <p class="muted-sm">在 AstrBot 内置 GSV 提供商或 <code>astrbot_plugin_GPT_SoVITS</code> 插件中填写以下地址：</p>
          ${kvRowHTML('GPT-SoVITS v2 端点', base + '/tts', 'astr-gsv-url')}
          ${kvRowHTML('带 Token 参数 URL（供不支持 Header 的旧插件）', base + '/tts?token=' + tokDisplay, 'astr-gsv-token-url')}`;

      const rpBlock = rp ? `
        <div class="hairline"></div>
        <h4 class="panel-title">角色扮演 (RP) 发语音附加包（不改原有人设）</h4>
        <p class="muted-sm">无需改动你已有的人设 Prompt，仅在末尾追加以下发语音辅助规则（只朗读口语台词，跳过 *动作*/括号旁白）。推荐触发：私聊 prob=100 · 群聊 prob=35 · cooldown=5s · text_limit=180 · 语速 0.88x（低语 0.82 / 俏皮 0.95）。</p>
        ${kvRowHTML('可选：过滤 *动作* / （旁白）防念出正则（填进 TTS 插件过滤规则）', ASTRBOT_RP_REGEX, 'astr-rp-regex')}
        <div class="code-box">
          <div class="muted-xs">发语音附加规则（无需改动既有人设，仅在 System Prompt 末尾追加）：</div>
          <pre class="pre-wrap">${escHtml(ASTRBOT_RP_VOICE_ADDON)}</pre>
        </div>
        <div class="btn-group">
          <button type="button" class="btn btn-primary btn-sm" data-bot-copy="astr-rp-prompt">复制发语音附加规则</button>
        </div>` : '';

      body.innerHTML = subTabs + mainCfg + rpBlock;
      return;
    }

    if (t === 'grok') {
      const subTabs = `
        <div class="segmented" data-bot-subseg="1">
          <button type="button" data-sub="0" class="seg-btn ${state.botSubMode === 0 ? 'is-active' : ''}">云电脑本机 CPU</button>
          <button type="button" data-sub="1" class="seg-btn ${state.botSubMode === 1 ? 'is-active' : ''}">远端 SKILL.md</button>
          <button type="button" data-sub="2" class="seg-btn ${state.botSubMode === 2 ? 'is-active' : ''}">远端 MCP</button>
        </div>`;

      if (state.botSubMode === 0) {
        const cpuSkill = buildGrokLocalCPUSkillMarkdown(rp);
        const step2 = rp
          ? '2. 导入下方「纯发语音附加 SKILL.md（RP 共存版）」：不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时生效（直连 127.0.0.1:9881，已配 --max-time 180 与可选情绪语速）：'
          : '2. 导入下方「云电脑本机 CPU SKILL.md」（直连 127.0.0.1:9881，已配 --max-time 180）：';
        body.innerHTML = `
          ${subTabs}
          <p class="muted-sm">Google Colab 会定时回收算力；24/7 常驻 Grok Bot 可直接在自己的 Linux 云电脑本机跑 CPU 模式（零穿透、免配置 Tailscale，5 秒语音约 15~40 秒；若追求 &lt;1 秒极速，请切到「远端 SKILL.md」连本机 GPU + Tailscale）。</p>
          <div class="code-box">
            <div class="muted-xs" style="margin-bottom:4px">1. 在 Grok Bot 云电脑终端一键安装并启动 CPU 模式（或在克隆仓库目录运行 <code>bash scripts/setup-cloud-cpu.sh --all</code>）：</div>
            <pre class="pre-wrap">${escHtml(CLOUD_CPU_INSTALL_CMD)}</pre>
          </div>
          <div class="btn-group">
            <button type="button" class="btn btn-sm" data-bot-copy="cloud-cpu-cmd">复制一键安装命令</button>
            <button type="button" class="btn btn-ghost btn-sm" data-bot-copy="cloud-cpu-local">复制仓库本地命令</button>
          </div>
          <p class="muted-sm">${escHtml(step2)}</p>
          <div class="code-box"><pre class="pre-wrap">${escHtml(cpuSkill)}</pre></div>
          <div class="btn-group">
            <button type="button" class="btn btn-primary btn-sm" data-bot-copy="grok-cpu-skill">${rp ? '复制本机 CPU RP SKILL.md' : '复制本机 CPU SKILL.md'}</button>
            <button type="button" class="btn btn-sm" data-bot-download="grok-cpu-skill">${rp ? '下载 SKILL-local-cpu-roleplay.md' : '下载 SKILL-local-cpu.md'}</button>
          </div>`;
      } else if (state.botSubMode === 1) {
        const mdPreview = buildSkillMarkdown('Grok Bot', rp, true);
        const step2 = rp
          ? '2. 导入下方「纯发语音附加 SKILL-roleplay.md（RP 共存版）」：不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时把口语台词转成 MP3 发送：'
          : '2. 导入下方标准 Agent Skill（SKILL.md）：';
        body.innerHTML = `
          ${subTabs}
          <p class="muted-sm">1. 在 Grok Bot「Settings → Computer → Tailscale」连入个人 Tailscale，或在左侧「远程隧道」填入公网 HTTPS 地址，直连本机 GPU 享受 &lt;1 秒极速合成。</p>
          <p class="muted-sm">${escHtml(step2)}</p>
          <div class="code-box"><pre class="pre-wrap">${escHtml(mdPreview)}</pre></div>
          <div class="btn-group">
            <button type="button" class="btn btn-primary btn-sm" data-bot-copy="skill-md">${rp ? '复制 RP SKILL.md' : '复制 SKILL.md'}</button>
            <button type="button" class="btn btn-sm" data-bot-download="skill-md">${rp ? '下载 SKILL-roleplay.md' : '下载 SKILL.md'}</button>
          </div>`;
      } else {
        const mcpPreview = buildMCPJSON(true);
        const mcpIntro = rp
          ? '在 Grok Bot 中通过「Connect apps」添加自定义 Streamable HTTP MCP。不改动你已有的人设 Prompt / Skill，仅在需要发语音条时把剥离 <code>*动作*</code>/<code>（旁白）</code> 后的纯口语台词传给 <code>tts_speak(format="mp3", speed_factor=0.88, return_audio=true)</code>（可选语速：0.82 / 0.88 / 0.95）：'
          : '在 Grok Bot 中通过「Connect apps」添加自定义 Streamable HTTP MCP。调用 <code>tts_speak</code> 可传 <code>format: "mp3"</code> 与 <code>return_audio: true</code> 直接获取音频块。';
        body.innerHTML = `
          ${subTabs}
          <p class="muted-sm">${mcpIntro}</p>
          ${kvRowHTML('MCP Endpoint URL', base + '/mcp', 'mcp-url')}
          ${kvRowHTML('Authorization Header', 'Bearer ' + tokDisplay, 'mcp-auth')}
          <div class="code-box"><pre class="pre-wrap">${escHtml(mcpPreview)}</pre></div>
          <div class="btn-group">
            <button type="button" class="btn btn-primary btn-sm" data-bot-copy="mcp-json">复制 MCP JSON</button>
          </div>`;
      }
      return;
    }

    if (t === 'muse') {
      const agentName = meta.name;
      const subTabs = `
        <div class="segmented" data-bot-subseg="1">
          <button type="button" data-sub="0" class="seg-btn ${state.botSubMode === 0 ? 'is-active' : ''}">SKILL.md 技能（推荐）</button>
          <button type="button" data-sub="1" class="seg-btn ${state.botSubMode === 1 ? 'is-active' : ''}">远端 HTTP MCP</button>
        </div>`;

      if (state.botSubMode === 0) {
        const mdPreview = buildSkillMarkdown(agentName, rp, true);
        const step1 = '1. Meta Muse 运行在云端 Secure VM，请先在左侧「远程隧道」填入公网 HTTPS 隧道地址（推荐 cloudflared）。';
        const step2 = rp
          ? '2. 导入下方「纯发语音附加 SKILL-roleplay.md（RP 共存版）」：不改动你已有的人设 Prompt、剧情或已有 Skill，仅在需要发语音条时把口语台词转成 MP3 发送：'
          : '2. 导入下方标准 Agent Skill（SKILL.md）：';
        body.innerHTML = `
          ${subTabs}
          <p class="muted-sm">${escHtml(step1)}</p>
          <p class="muted-sm">${escHtml(step2)}</p>
          <div class="code-box"><pre class="pre-wrap">${escHtml(mdPreview)}</pre></div>
          <div class="btn-group">
            <button type="button" class="btn btn-primary btn-sm" data-bot-copy="skill-md">${rp ? '复制 RP SKILL.md' : '复制 SKILL.md'}</button>
            <button type="button" class="btn btn-sm" data-bot-download="skill-md">${rp ? '下载 SKILL-roleplay.md' : '下载 SKILL.md'}</button>
          </div>`;
      } else {
        const mcpPreview = buildMCPJSON(true);
        const mcpIntro = rp
          ? '添加自定义 Streamable HTTP MCP。不改动你已有的人设 Prompt / Skill，仅在需要发语音条时把剥离 <code>*动作*</code>/<code>（旁白）</code> 后的纯口语台词传给 <code>tts_speak(format="mp3", speed_factor=0.88, return_audio=true)</code>（可选语速：0.82 / 0.88 / 0.95）：'
          : '添加自定义 Streamable HTTP MCP。调用 <code>tts_speak</code> 可传 <code>format: "mp3"</code> 与 <code>return_audio: true</code> 直接获取音频块。';
        body.innerHTML = `
          ${subTabs}
          <p class="muted-sm">${mcpIntro}</p>
          ${kvRowHTML('MCP Endpoint URL', base + '/mcp', 'mcp-url')}
          ${kvRowHTML('Authorization Header', 'Bearer ' + tokDisplay, 'mcp-auth')}
          <div class="code-box"><pre class="pre-wrap">${escHtml(mcpPreview)}</pre></div>
          <div class="btn-group">
            <button type="button" class="btn btn-primary btn-sm" data-bot-copy="mcp-json">复制 MCP JSON</button>
          </div>`;
      }
      return;
    }

    if (t === 'mcp') {
      const mcpPreview = buildMCPJSON(true);
      body.innerHTML = `
        <p class="muted-sm">粘贴到 Claude Desktop / Cursor / Antigravity 的 MCP 配置中，直接调用 <code>tts_speak</code> 等语音工具：</p>
        <div class="code-box"><pre class="pre-wrap">${escHtml(mcpPreview)}</pre></div>
        ${rp ? '<p class="muted-sm">RP 发语音附加提示：无需改动你已有的人设 Prompt / Skill，仅在需要发语音条时把剥离 <code>*动作*</code> 与 <code>（旁白）</code> 后的纯口语台词传入 <code>tts_speak(text=..., format="mp3", speed_factor=0.88)</code>（可选语速：0.82 / 0.88 / 0.95）。</p>' : ''}
        <div class="btn-group">
          <button type="button" class="btn btn-primary btn-sm" data-bot-copy="mcp-json">复制 Streamable HTTP MCP 配置</button>
          <button type="button" class="btn btn-sm" data-bot-copy="stdio-cmd">复制本机 stdio 命令</button>
        </div>`;
      return;
    }

    // Mobile / Remote Pairing
    const codeDisplay = state.botRevealKey
      ? buildConnectCode()
      : `siyin://connect?name=siyin-server&url=${encodeURIComponent(base)}&token=${maskToken(effectiveBotToken())}`;
    body.innerHTML = `
      <p class="muted-sm">在手机或另一台电脑的 Siyin-Next 桌面客户端 →「设置」→ 粘贴下方连接码即可一键配对（或直接用手机浏览器打开本 Web 控制台）：</p>
      ${kvRowHTML('跨端一键连接码', codeDisplay, 'connect-code')}
      ${kvRowHTML('Web 控制台地址', base + '/web/', 'web-url')}`;
  }

  function handleBotCopy(kind) {
    const base = effectiveBotBaseURL();
    const tok = effectiveBotToken();
    const rp = state.botUseCase === 'roleplay';
    const agentName = BOT_TARGETS[state.botTarget].name;
    switch (kind) {
      case 'astr-openai-url': copyText(base + '/v1', 'API Base URL'); break;
      case 'bot-key': copyText(tok, 'API Key'); break;
      case 'astr-params': copyText('Model: siyin-v5turbo · Voice: si · Format: mp3', '推荐参数'); break;
      case 'astr-gsv-url': copyText(base + '/tts', 'GPT-SoVITS 端点'); break;
      case 'astr-gsv-token-url': copyText(base + '/tts?token=' + tok, '带 Token URL'); break;
      case 'astr-rp-regex': copyText(ASTRBOT_RP_REGEX, 'RP 过滤正则'); break;
      case 'astr-rp-prompt': copyText(ASTRBOT_RP_VOICE_ADDON, '发语音附加规则'); break;
      case 'cloud-cpu-cmd': copyText(CLOUD_CPU_INSTALL_CMD, '云电脑 CPU 一键安装命令'); break;
      case 'cloud-cpu-local': copyText('bash scripts/setup-cloud-cpu.sh --all', 'setup-cloud-cpu.sh 命令'); break;
      case 'grok-cpu-skill': copyText(buildGrokLocalCPUSkillMarkdown(rp), rp ? 'SKILL-local-cpu-roleplay.md' : 'SKILL-local-cpu.md'); break;
      case 'skill-md': copyText(buildSkillMarkdown(agentName, rp, false), rp ? 'SKILL-roleplay.md' : 'SKILL.md'); break;
      case 'mcp-url': copyText(base + '/mcp', 'MCP URL'); break;
      case 'mcp-auth': copyText('Bearer ' + tok, 'Authorization Header'); break;
      case 'mcp-json': copyText(buildMCPJSON(false), 'MCP JSON'); break;
      case 'stdio-cmd': copyText('siyin mcp', 'stdio 命令'); break;
      case 'connect-code': copyText(buildConnectCode(), '跨端连接码'); break;
      case 'web-url': copyText(base + '/web/', 'Web 控制台地址'); break;
    }
  }

  async function testBotConnectivity() {
    const base = effectiveBotBaseURL().replace(/\/+$/, '');
    const tok = effectiveBotToken();
    const msgEl = $('bot-test-msg');
    if (base.includes('<')) {
      msgEl.className = 'muted-sm text-danger';
      msgEl.textContent = '请先填写有效的隧道地址或切换为「当前服务地址」。';
      return;
    }
    msgEl.className = 'muted-sm';
    msgEl.textContent = `正在测试 ${base}/v1/models 与 /v1/health…`;

    try {
      const headers = { Authorization: 'Bearer ' + tok };
      const mRes = await fetch(base + '/v1/models', { headers });
      if (!mRes.ok) throw new Error(`/v1/models 返回 HTTP ${mRes.status}`);
      const hRes = await fetch(base + '/v1/health', { headers });
      if (!hRes.ok) throw new Error(`/v1/health 返回 HTTP ${hRes.status}`);
      const h = await hRes.json();
      msgEl.className = 'muted-sm text-success';
      if (h && h.ok) {
        msgEl.textContent = '连接完全正常！鉴权通过，OpenAI / GPT-SoVITS / MCP 与推理引擎均已就绪。';
      } else {
        msgEl.textContent = '网关鉴权与接口连通正常！提醒：推理引擎当前未启动，可前往「性能监控」启动。';
      }
    } catch (e) {
      msgEl.className = 'muted-sm text-danger';
      msgEl.textContent = '连通性测试失败：' + e.message;
    }
  }

  /* ===== Monitor & Inline SVG Chart ===== */
  function renderMonitor() {
    const st = state.status;
    if (!st) return;

    const desc = $('mon-engine-desc');
    if (st.engine_ok) {
      desc.textContent = `推理引擎运行中 · 默认音色 ${st.voice || 'si'} · ${Math.round((st.sample_rate || 24000) / 1000)} kHz`;
    } else if (st.starting) {
      desc.textContent = '正在加载模型并预热推理引擎，请稍候…';
    } else if (st.runtime_ready) {
      desc.textContent = '已检测到本地模型与运行时，点击「启动引擎」开始提供语音合成服务。';
    } else {
      desc.textContent = '未检测到已就绪的推理引擎（请确认模型挂载目录或通过桌面端/CLI 安装运行时）。';
    }

    const gpu = st.gpu;
    const tempEl = $('stat-temp');
    const vramEl = $('stat-vram');
    const vramBar = $('stat-vram-bar');
    const utilEl = $('stat-util');
    const nameEl = $('stat-gpu-name');

    if (gpu) {
      const tc = Number(gpu.gpu_temp_c || 0);
      tempEl.textContent = tc + '°C';
      tempEl.className = 'stat-value tabular ' + (tc >= 80 ? 'text-danger' : tc >= 75 ? 'text-warn' : '');

      const usedGB = (Number(gpu.vram_used_mb || 0) / 1024).toFixed(1);
      const totalGB = (Number(gpu.vram_total_mb || 0) / 1024).toFixed(1);
      const pct = gpu.vram_total_mb > 0 ? Math.min(100, Math.round((gpu.vram_used_mb / gpu.vram_total_mb) * 100)) : 0;
      vramEl.textContent = `${usedGB} / ${totalGB} GB`;
      vramBar.style.width = pct + '%';

      utilEl.textContent = Number(gpu.gpu_util_pct || 0) + '%';
      nameEl.textContent = gpu.gpu || 'NVIDIA GPU';
    } else {
      tempEl.textContent = 'N/A';
      tempEl.className = 'stat-value tabular';
      vramEl.textContent = '--';
      vramBar.style.width = '0%';
      utilEl.textContent = '--';
      nameEl.textContent = 'CPU 模式或未检测到 NVIDIA GPU';
    }

    renderLoadChart(Array.isArray(st.history) ? st.history : []);
  }

  function renderLoadChart(history) {
    const svg = $('mon-chart-svg');
    $('mon-samples-count').textContent = `${history.length} 采样点`;

    const W = 720, H = 200;
    const padL = 36, padR = 12, padT = 14, padB = 22;
    const plotW = W - padL - padR;
    const plotH = H - padT - padB;

    const gridLines = [0, 25, 50, 75, 100].map((v) => {
      const y = (padT + plotH * (1 - v / 100)).toFixed(1);
      return `
        <line x1="${padL}" y1="${y}" x2="${W - padR}" y2="${y}" stroke="var(--border)" stroke-width="1" />
        <text x="${padL - 6}" y="${Number(y) + 4}" text-anchor="end" fill="var(--text-muted)" font-size="10">${v}</text>`;
    }).join('');

    if (history.length < 2) {
      svg.innerHTML = gridLines +
        `<text x="${W / 2}" y="${H / 2}" text-anchor="middle" fill="var(--text-muted)" font-size="12">等待采集更多 GPU 遥测样本…</text>`;
      return;
    }

    const gpuPts = [];
    const tempPts = [];
    const n = history.length;

    for (let i = 0; i < n; i++) {
      const x = padL + (i / (n - 1)) * plotW;
      const g = history[i].gpu != null ? Math.max(0, Math.min(100, history[i].gpu)) : null;
      const t = history[i].temp_c != null ? Math.max(0, Math.min(100, history[i].temp_c)) : null;
      if (g != null) gpuPts.push([x, padT + plotH * (1 - g / 100)]);
      if (t != null) tempPts.push([x, padT + plotH * (1 - t / 100)]);
    }

    let paths = '';
    if (gpuPts.length >= 2) {
      const lineD = gpuPts.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
      const firstX = gpuPts[0][0].toFixed(1);
      const lastX = gpuPts[gpuPts.length - 1][0].toFixed(1);
      const baseY = (padT + plotH).toFixed(1);
      const areaD = `${lineD} L${lastX},${baseY} L${firstX},${baseY} Z`;
      paths += `<path d="${areaD}" fill="var(--accent-soft)" />`;
      paths += `<path d="${lineD}" fill="none" stroke="var(--accent)" stroke-width="2" stroke-linejoin="round" />`;
    }
    if (tempPts.length >= 2) {
      const tD = tempPts.map((p, idx) => `${idx === 0 ? 'M' : 'L'}${p[0].toFixed(1)},${p[1].toFixed(1)}`).join(' ');
      paths += `<path d="${tD}" fill="none" stroke="var(--warning)" stroke-width="1.6" stroke-dasharray="4 3" stroke-linejoin="round" />`;
    }

    svg.innerHTML = gridLines + paths;
  }

  /* ===== Settings: Updates, Upstream, Params, Tokens ===== */
  function renderUpdateCard() {
    const st = state.status;
    if (!st) return;
    const upd = st.app_update || {};
    const curVer = st.app_version || upd.current_version || 'v0.1.0';
    const lockedRepo = (upd.repo && upd.repo.trim()) ? upd.repo.trim() : 'VOfficial404/Siyin-Next';
    $('upd-repo-readonly').textContent = `更新源：${lockedRepo}（固定官方源）`;

    const summary = $('upd-summary');
    if (upd.error) {
      summary.textContent = `当前版本：${curVer} · 检查提示：${upd.error}`;
    } else if (upd.has_update && upd.latest_version) {
      summary.textContent = upd.ignored
        ? `当前版本：${curVer} · 最新版本 ${upd.latest_version}（已忽略提醒）`
        : `当前版本：${curVer} · 发现新版本 ${upd.latest_version}！`;
    } else if (upd.latest_version) {
      summary.textContent = `当前版本：${curVer} · 已是最新版本（${upd.latest_version}）`;
    } else {
      summary.textContent = `当前版本：${curVer} · 点击「检查新版本」查询 GitHub Release`;
    }

    const relLink = $('upd-release-link');
    const releaseHref = (upd.release_url && /^https?:\/\//i.test(upd.release_url))
      ? upd.release_url
      : `https://github.com/${lockedRepo}/releases`;
    relLink.href = releaseHref;
    relLink.hidden = false;

    const ignBtn = $('upd-ignore-btn');
    if (st.can_admin && upd.has_update && upd.latest_version) {
      ignBtn.hidden = false;
      ignBtn.textContent = upd.ignored ? '恢复提醒' : '忽略此版本';
    } else {
      ignBtn.hidden = true;
    }

    const notesBox = $('upd-notes-box');
    if (upd.release_notes && upd.release_notes.trim()) {
      $('upd-notes-text').textContent = upd.release_notes.trim();
      notesBox.hidden = false;
    } else {
      notesBox.hidden = true;
    }
  }

  function renderTokens() {
    const list = $('token-list');
    if (!state.tokens.length) {
      list.innerHTML = '<p class="muted-sm">暂无 Token 记录</p>';
      return;
    }
    list.innerHTML = state.tokens.map((t) => {
      const roleLabel = t.role === 'admin' ? '管理员' : '只读客户端';
      let right = '';
      if (t.revoked) {
        right = '<span class="muted-xs">已吊销</span>';
      } else if (t.id === 'primary') {
        right = '<span class="muted-xs">主密钥</span>';
      } else {
        right = `<button type="button" class="btn btn-danger btn-xs" data-revoke-id="${escHtml(t.id)}">吊销</button>`;
      }
      return `
        <div class="token-row">
          <div>
            <span class="token-name">${escHtml(t.name)}</span>
            <span class="muted-xs">（${roleLabel}）</span>
          </div>
          <span class="token-preview">${escHtml(t.preview)}</span>
          <div>${right}</div>
        </div>`;
    }).join('');
  }

  /* ===== Event Binding ===== */
  function bindEvents() {
    // Login
    $('login-toggle-vis').addEventListener('click', () => {
      const inp = $('login-token');
      const show = inp.type === 'password';
      inp.type = show ? 'text' : 'password';
      $('login-toggle-vis').textContent = show ? '隐藏' : '显示';
    });

    $('login-form').addEventListener('submit', (e) => {
      e.preventDefault();
      verifyAndEnter($('login-token').value);
    });

    // Topbar & Navigation
    document.querySelectorAll('.nav-item[data-tab]').forEach((btn) => {
      btn.addEventListener('click', () => switchTab(btn.dataset.tab));
    });

    $('topbar-status-pill').addEventListener('click', () => switchTab('monitor'));
    $('topbar-update-pill').addEventListener('click', () => switchTab('settings'));
    $('logout-btn').addEventListener('click', () => handleLogout(''));
    $('notice-close').addEventListener('click', () => showNotice(''));

    $('topbar-theme-btn').addEventListener('click', () => {
      const order = ['auto', 'light', 'dark'];
      const next = order[(order.indexOf(state.theme) + 1) % order.length];
      applyTheme(next);
    });

    document.querySelectorAll('#settings-theme-seg .seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => applyTheme(btn.dataset.val));
    });

    // Studio
    $('studio-text').addEventListener('input', updateStudioCounter);
    $('studio-text').addEventListener('keydown', (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
        e.preventDefault();
        studioPreview();
      }
    });

    $('studio-clear').addEventListener('click', () => {
      $('studio-text').value = '';
      $('studio-title').value = '';
      updateStudioCounter();
    });

    $('studio-import-txt').addEventListener('change', (e) => {
      const file = e.target.files && e.target.files[0];
      if (!file) return;
      const reader = new FileReader();
      reader.onload = () => {
        $('studio-text').value = String(reader.result || '');
        if (!$('studio-title').value.trim()) {
          $('studio-title').value = file.name.replace(/\.txt$/i, '');
        }
        updateStudioCounter();
        showNotice('已导入文本：' + file.name);
      };
      reader.readAsText(file, 'utf-8');
      e.target.value = '';
    });

    document.querySelectorAll('[data-sample]').forEach((btn) => {
      btn.addEventListener('click', () => {
        $('studio-text').value = btn.dataset.sample || '';
        updateStudioCounter();
      });
    });

    $('studio-voice').addEventListener('change', updateStudioVoiceHeading);

    $('studio-speed').addEventListener('input', (e) => {
      $('studio-speed-val').textContent = parseFloat(e.target.value).toFixed(2) + 'x';
    });

    $('studio-speed-reset').addEventListener('click', () => {
      $('studio-speed').value = '0.88';
      $('studio-speed-val').textContent = '0.88x';
    });

    document.querySelectorAll('#studio-lang-seg .seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.studioLang = btn.dataset.val;
        document.querySelectorAll('#studio-lang-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', b === btn);
        });
      });
    });

    document.querySelectorAll('#studio-sr-seg .seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.studioSR = Number(btn.dataset.val);
        document.querySelectorAll('#studio-sr-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', b === btn);
        });
      });
    });

    $('studio-preview-btn').addEventListener('click', studioPreview);
    $('studio-submit-btn').addEventListener('click', studioSubmitTask);

    // Library
    document.querySelectorAll('#library-format-seg .seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.exportFormat = btn.dataset.val;
        document.querySelectorAll('#library-format-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', b === btn);
        });
        renderLibrary();
      });
    });

    $('library-pause-btn').addEventListener('click', async () => {
      try {
        const res = await apiJSON('/api/v1/queue/pause', { method: 'POST' });
        showNotice(res.paused ? '合成队列已暂停' : '合成队列已恢复');
        await refreshCycle();
      } catch (e) {
        showNotice('操作失败：' + e.message);
      }
    });

    $('library-refresh-btn').addEventListener('click', () => fetchTasks());

    $('library-list').addEventListener('click', (e) => {
      const gotoBtn = e.target.closest('[data-empty-goto]');
      if (gotoBtn) {
        switchTab(gotoBtn.dataset.emptyGoto);
        return;
      }
      const btn = e.target.closest('[data-act]');
      if (btn) {
        handleTaskAction(btn.dataset.act, btn.dataset.id);
      }
    });

    // Bot Wizard
    document.querySelectorAll('#bot-target-tabs .pill-tab').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.botTarget = btn.dataset.target;
        state.botSubMode = 0;
        $('bot-test-msg').textContent = '';
        document.querySelectorAll('#bot-target-tabs .pill-tab').forEach((b) => {
          b.classList.toggle('is-active', b === btn);
        });
        renderBotGuide();
      });
    });

    document.querySelectorAll('#bot-usecase-seg .seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.botUseCase = btn.dataset.val;
        document.querySelectorAll('#bot-usecase-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', b === btn);
        });
        renderBotGuide();
      });
    });

    document.querySelectorAll('#bot-scope-seg .seg-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.botScope = btn.dataset.val;
        document.querySelectorAll('#bot-scope-seg .seg-btn').forEach((b) => {
          b.classList.toggle('is-active', b === btn);
        });
        renderBotGuide();
      });
    });

    $('bot-tunnel-url').addEventListener('input', (e) => {
      state.botTunnelURL = e.target.value;
      renderBotGuide();
    });

    $('bot-tailscale-fill').addEventListener('click', () => {
      const ts = detectTailscaleIP();
      if (!ts) return;
      const port = (state.network && state.network.port) || (state.status && state.status.lan_port) || 9890;
      const url = `http://${ts.address}:${port}`;
      state.botTunnelURL = url;
      $('bot-tunnel-url').value = url;
      renderBotGuide();
    });

    $('bot-copy-cf').addEventListener('click', () => {
      copyText(`cloudflared tunnel --url ${window.location.origin}`, 'cloudflared 命令');
    });

    $('bot-copy-ts').addEventListener('click', () => {
      const port = window.location.port || '9881';
      copyText(`tailscale funnel ${port}`, 'tailscale funnel 命令');
    });

    $('bot-lan-toggle').addEventListener('click', async () => {
      const enabled = !(state.network && state.network.enabled);
      const port = parseInt($('bot-lan-port').value, 10) || 9890;
      try {
        await apiJSON('/api/v1/admin/network', {
          method: 'POST',
          json: { enabled, port },
        });
        showNotice(enabled ? `已开启局域网监听 :${port}` : '已关闭局域网监听');
        await fetchNetwork();
        await refreshCycle();
        renderBotGuide();
      } catch (e) {
        showNotice('局域网设置失败：' + e.message);
      }
    });

    $('bot-reveal-key').addEventListener('click', () => {
      state.botRevealKey = !state.botRevealKey;
      renderBotGuide();
    });

    $('bot-copy-key').addEventListener('click', () => {
      copyText(effectiveBotToken(), '调用 Key');
    });

    $('bot-mint-key').addEventListener('click', async () => {
      const name = BOT_TARGETS[state.botTarget].name;
      try {
        const rec = await apiJSON('/api/v1/admin/tokens', {
          method: 'POST',
          json: { name, role: 'client' },
        });
        state.botMintedToken = rec.token || '';
        showNotice(`已为 ${name} 签发只读 Client Key 并自动填入配置`);
        renderBotGuide();
        fetchTokens();
      } catch (e) {
        showNotice('签发 Key 失败：' + e.message);
      }
    });

    $('bot-goto-settings').addEventListener('click', () => switchTab('settings'));
    $('bot-test-btn').addEventListener('click', testBotConnectivity);

    $('bot-guide-body').addEventListener('click', (e) => {
      const subBtn = e.target.closest('[data-sub]');
      if (subBtn) {
        state.botSubMode = Number(subBtn.dataset.sub);
        renderBotGuide();
        return;
      }
      const copyBtn = e.target.closest('[data-bot-copy]');
      if (copyBtn) {
        handleBotCopy(copyBtn.dataset.botCopy);
        return;
      }
      const dlBtn = e.target.closest('[data-bot-download]');
      if (dlBtn) {
        const rp = state.botUseCase === 'roleplay';
        const kind = dlBtn.dataset.botDownload;
        let content;
        let filename;
        if (kind === 'grok-cpu-skill') {
          content = buildGrokLocalCPUSkillMarkdown(rp);
          filename = rp ? 'SKILL-local-cpu-roleplay.md' : 'SKILL-local-cpu.md';
        } else {
          const agentName = BOT_TARGETS[state.botTarget].name;
          content = buildSkillMarkdown(agentName, rp, false);
          filename = rp ? 'SKILL-roleplay.md' : 'SKILL.md';
        }
        downloadBlob(new Blob([content], { type: 'text/markdown;charset=utf-8' }), filename);
        showNotice('已下载 ' + filename);
      }
    });

    // Monitor
    $('mon-start-btn').addEventListener('click', async () => {
      try {
        await apiJSON('/api/v1/admin/service/start', { method: 'POST', json: {} });
        showNotice('已请求启动推理引擎，模型加载中…');
        await refreshCycle();
      } catch (e) {
        showNotice('启动引擎失败：' + e.message);
      }
    });

    $('mon-stop-btn').addEventListener('click', async () => {
      try {
        await apiJSON('/api/v1/admin/service/stop', { method: 'POST', json: {} });
        showNotice('已停止推理引擎');
        await refreshCycle();
      } catch (e) {
        showNotice('停止引擎失败：' + e.message);
      }
    });

    // Settings: GitHub App Update
    $('upd-check-btn').addEventListener('click', async () => {
      const btn = $('upd-check-btn');
      btn.disabled = true;
      btn.textContent = '检查中…';
      try {
        const isAdmin = !!(state.status && state.status.can_admin);
        const upd = isAdmin
          ? await apiJSON('/api/v1/admin/update/check', { method: 'POST', json: {} })
          : await apiJSON('/api/v1/update');
        if (state.status) state.status.app_update = upd;
        renderStatus();
        if (upd.error) {
          showNotice('检查更新提示：' + upd.error);
        } else if (upd.has_update) {
          showNotice(`发现新版本 ${upd.latest_version}！`);
        } else {
          showNotice('当前已是最新版本');
        }
      } catch (e) {
        showNotice('检查更新失败：' + e.message);
      } finally {
        btn.disabled = false;
        btn.textContent = '检查新版本';
      }
    });

    $('upd-ignore-btn').addEventListener('click', async () => {
      const upd = (state.status && state.status.app_update) || {};
      const nextIgnored = upd.ignored ? '' : (upd.latest_version || '');
      try {
        const res = await apiJSON('/api/v1/admin/update/config', {
          method: 'POST',
          json: { ignored_version: nextIgnored },
        });
        if (state.status) state.status.app_update = res;
        renderStatus();
        showNotice(nextIgnored ? `已忽略版本 ${nextIgnored} 的提醒` : '已恢复新版本提醒');
      } catch (e) {
        showNotice('更新提醒设置失败：' + e.message);
      }
    });

    $('upd-copy-docker').addEventListener('click', () => {
      copyText('docker compose pull && docker compose up -d', 'Docker 升级命令');
    });

    // Settings: Upstream Sync
    $('upstream-check-btn').addEventListener('click', async () => {
      showNotice('正在检查上游 Arutoria2024/Siyin…', 3000);
      try {
        const u = await apiJSON('/api/v1/admin/upstream');
        state.upstream = u;
        if (u.error) {
          $('upstream-summary').textContent = '检查失败：' + u.error;
        } else if (u.has_update) {
          $('upstream-summary').textContent = `发现上游更新：${u.current_tag} → ${u.latest_tag} · ${u.commit_message || ''}`;
          showNotice(`发现上游新版本 ${u.latest_tag}`);
        } else {
          $('upstream-summary').textContent = `已与上游保持同步：${u.current_tag || '最新'} (${(u.current_commit || '').slice(0, 7)})`;
          showNotice('上游已是最新版本');
        }
      } catch (e) {
        showNotice('检查上游失败：' + e.message);
      }
    });

    $('upstream-sync-btn').addEventListener('click', async () => {
      showNotice('正在拉取上游 sidecar 与音色清单（保留本机 Token）…', 5000);
      try {
        const res = await apiJSON('/api/v1/admin/upstream/sync', { method: 'POST', json: {} });
        showNotice(`上游同步完成：新增音色 ${res.voices_added || 0} 个，更新 ${(res.copied_paths || []).length} 项`);
        await fetchVoices();
      } catch (e) {
        showNotice('同步上游失败：' + e.message);
      }
    });

    $('voices-rescan-btn').addEventListener('click', async () => {
      try {
        const res = await apiJSON('/api/v1/admin/voices/rescan', { method: 'POST', json: {} });
        if (Array.isArray(res.voices) && res.voices.length) {
          state.voices = res.voices;
          renderVoiceSelectors();
        }
        showNotice(`音色扫描完成：新增 ${res.added || 0} 个，当前共 ${state.voices.length} 个`);
      } catch (e) {
        showNotice('扫描音色失败：' + e.message);
      }
    });

    // Settings: Default Synthesis Params
    $('params-save-btn').addEventListener('click', async () => {
      const args = {};
      const voice = $('param-voice').value;
      if (voice) args.default_voice = voice;
      const spd = parseFloat($('param-speed').value);
      if (!Number.isNaN(spd) && spd >= 0.1 && spd <= 4.0) args.speed_factor = spd;
      const steps = parseInt($('param-steps').value, 10);
      if (!Number.isNaN(steps) && steps >= 1 && steps <= 48) args.sample_steps = steps;
      const pause = parseInt($('param-pause').value, 10);
      if (!Number.isNaN(pause) && pause >= 0 && pause <= 5000) args.segment_pause_ms = pause;

      try {
        await apiJSON('/api/v1/admin/params', { method: 'POST', json: args });
        showNotice('默认合成参数已保存并热生效');
        await refreshCycle();
      } catch (e) {
        showNotice('保存参数失败：' + e.message);
      }
    });

    // Settings: Token Management
    $('token-mint-form').addEventListener('submit', async (e) => {
      e.preventDefault();
      const name = $('token-new-name').value.trim() || 'Client Key';
      const role = $('token-new-role').value;
      try {
        const rec = await apiJSON('/api/v1/admin/tokens', {
          method: 'POST',
          json: { name, role },
        });
        $('token-new-name').value = '';
        $('token-created-value').textContent = rec.token || '';
        $('token-created-banner').hidden = false;
        showNotice(`已签发新密钥：${rec.name}`);
        await fetchTokens();
      } catch (e2) {
        showNotice('签发密钥失败：' + e2.message);
      }
    });

    $('token-copy-created').addEventListener('click', () => {
      copyText($('token-created-value').textContent, '新签发密钥');
    });

    $('token-list').addEventListener('click', async (e) => {
      const btn = e.target.closest('[data-revoke-id]');
      if (!btn) return;
      const id = btn.dataset.revokeId;
      try {
        await apiJSON('/api/v1/admin/tokens/revoke', {
          method: 'POST',
          json: { id },
        });
        showNotice('已吊销密钥：' + id);
        await fetchTokens();
      } catch (err) {
        showNotice('吊销失败：' + err.message);
      }
    });
  }

  /* ===== Boot ===== */
  function init() {
    let savedTheme = 'auto';
    let savedToken = '';
    try {
      savedTheme = localStorage.getItem(STORAGE_THEME) || 'auto';
      savedToken = localStorage.getItem(STORAGE_TOKEN) || '';
    } catch (_) {}

    applyTheme(savedTheme);
    bindEvents();
    updateStudioCounter();

    if (savedToken) {
      verifyAndEnter(savedToken);
    } else {
      showLogin('');
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
