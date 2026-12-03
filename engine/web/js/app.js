// PraiseROAD 화면 — 확정 디자인 'A · 주보'
// made by. Nevertheless_D
'use strict';

const PR = (window.PR = window.PR || {});
const T = new URLSearchParams(location.search).get('t') || '';
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => Array.from(el.querySelectorAll(s));
const bridge = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.praiseroad;
if (bridge || /PraiseROADShell/.test(navigator.userAgent)) document.body.classList.add('native');

function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
const key = (k) => String(k || '').replace(/^([A-G])b/, '$1♭').replace(/^([A-G])#/, '$1♯');
const FEEL = { fast: '빠르게', mid: '보통', slow: '느리게' };

// ---------------------------------------------------------------- 엔진 요청

async function api(path, body) {
  const init = { method: body === undefined ? 'GET' : 'POST', headers: { 'x-token': T } };
  if (body !== undefined) { init.body = JSON.stringify(body); init.headers['content-type'] = 'application/json'; }
  let res;
  for (let i = 0; i < 2; i++) {
    try { res = await fetch(path, init); break; } catch (e) {
      if (i === 1) throw new Error('앱 엔진과 연결이 끊겼어요. 잠시 뒤 다시 시도해 주세요');
      await new Promise((r) => setTimeout(r, 700));
    }
  }
  let data = {};
  try { data = await res.json(); } catch (e) { /* 내용 없음 */ }
  if (!res.ok || data.ok === false) throw new Error(data.error || '문제가 생겼어요. 다시 시도해 주세요');
  return data;
}

const clientErrs = [];
function logClient(msg) {
  clientErrs.push(String(msg).slice(0, 500));
  clearTimeout(logClient.t);
  logClient.t = setTimeout(() => api('/api/clientlog', { items: clientErrs.splice(0) }).catch(() => {}), 800);
}
window.addEventListener('error', (e) => logClient(`${e.message} @ ${(e.filename || '').split('/').pop()}:${e.lineno}`));
window.addEventListener('unhandledrejection', (e) => logClient('promise: ' + (e.reason && (e.reason.stack || e.reason.message) || e.reason)));

function toast(msg, opts = {}) {
  const el = $('#toast');
  el.className = 'toast on' + (opts.err ? ' err' : '');
  el.innerHTML = esc(msg) + (opts.action ? ` <button type="button" class="link" data-act="${opts.action}" data-arg="${esc(opts.arg || '')}">${esc(opts.label)}</button>` : '');
  clearTimeout(toast.t);
  toast.t = setTimeout(() => { el.className = 'toast'; }, opts.ms || (opts.err ? 6000 : 3200));
}

// ---------------------------------------------------------------- 상태

const S = (PR.S = {
  screen: 'home', stack: [],
  settings: {}, scan: {}, update: null,
  lib: null, libView: 'all', libTag: '', libQuery: '', libSel: null, song: null, songEdit: null,
  contis: [], conti: null, making: false, alts: null,
  form: { topic: '', verse: '', count: 5, kind: '주일 예배', date: '' },
});

function nextSunday() {
  const d = new Date();
  while (d.getDay() !== 0) d.setDate(d.getDate() + 1);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}
function fmtDate(s) {
  if (!s) return '';
  const [y, m, d] = s.split('-').map(Number);
  return `${m}월 ${d}일`;
}

function applyTheme() {
  const a = S.settings.appearance;
  if (a === 'light' || a === 'dark') document.documentElement.dataset.theme = a;
  else delete document.documentElement.dataset.theme;
}

// ---------------------------------------------------------------- 화면 옮기기 (⌫ = 뒤로)

function go(screen, push = true) {
  if (S.screen === screen) { render(); return; }
  if (screen === 'home') S.stack = [];
  else if (push && S.screen !== 'setup') S.stack.push(S.screen);
  S.screen = screen;
  S.alts = null;
  if (screen === 'library' && !S.lib) loadLibrary();
  render();
}
function back() {
  if ($('#overlay').hidden === false) { closeOverlay(); return true; }
  if (S.alts) { S.alts = null; render(); return true; }
  if (S.screen === 'home') return false;
  if (S.screen === 'setup' && (!S.settings.folder || !(S.lib && S.lib.counts.all))) return false;
  const prev = S.stack.pop() || 'home';
  S.screen = prev;
  render();
  return true;
}
PR.go = go;

// ---------------------------------------------------------------- 불러오기

async function loadSettings() {
  S.settings = await api('/api/settings');
  applyTheme();
}
async function loadContis() {
  S.contis = (await api('/api/conti/list')).items || [];
}
async function loadLibrary() {
  try {
    S.lib = await api('/api/library');
    if (S.screen === 'library') render();
    else renderSide();
  } catch (e) { toast(e.message, { err: true }); }
}
async function openConti(id) {
  try {
    const r = await api('/api/conti/get?id=' + encodeURIComponent(id));
    S.conti = r.conti;
    S.form = { topic: r.conti.topic, verse: r.conti.verse || '', count: r.conti.count, kind: r.conti.kind, date: r.conti.date };
    S.alts = null;
    if (S.screen !== 'home') go('home'); else render();
  } catch (e) { toast(e.message, { err: true }); }
}

// ---------------------------------------------------------------- 그리기

const view = $('#view');

function render() {
  document.body.classList.toggle('setup', S.screen === 'setup');
  renderSide();
  renderHead();
  if (S.screen === 'setup') view.innerHTML = setupHTML();
  else if (S.screen === 'library') view.innerHTML = libraryHTML();
  else view.innerHTML = homeHTML();
  afterRender();
}

function renderHead() {
  const t = S.screen === 'library' ? '라이브러리' : S.screen === 'setup' ? '' : (S.conti ? `${fmtDate(S.conti.date)} 콘티` : '새 콘티');
  $('#headTitle').textContent = t;
}

function scanLine() {
  const p = S.scan || {};
  if (p.state === 'reading') return `<div class="scan-mini"><span>악보 읽는 중 · ${p.done}/${p.total}장</span><div class="bar"><i style="width:${pct(p)}%"></i></div></div>`;
  if (p.state === 'tagging') return `<div class="scan-mini"><span>맥 안의 AI가 주제를 다듬는 중 · ${p.done}/${p.total}</span><div class="bar"><i style="width:${pct(p)}%"></i></div></div>`;
  if (p.state === 'listing') return '<span>악보 폴더를 살펴보는 중…</span>';
  if (p.state === 'paused') return `<span>악보 읽기를 멈췄어요 · <button type="button" class="link" data-act="scan-resume">이어서 읽기</button></span>`;
  const n = S.lib ? S.lib.counts.all : p.songs;
  return `<span>악보 ${n || 0}곡${p.state === 'done' || !p.state || p.state === 'idle' ? ' · 모두 읽음' : ''}</span>`;
}
function pct(p) { return p.total ? Math.min(100, Math.round((p.done / p.total) * 100)) : 0; }

function renderSide() {
  const body = $('#sideBody');
  const foot = $('#sideFoot');
  if (S.screen === 'library') {
    const c = (S.lib && S.lib.counts) || { all: 0, check: 0, multi: 0, hymn: 0 };
    const rows = [['all', '모든 곡', c.all], ['check', '확인 필요', c.check], ['multi', '여러 키 버전', c.multi], ['hymn', '찬송가', c.hymn]];
    const tags = ((S.lib && S.lib.tags) || []).slice(0, 18);
    body.innerHTML = `
      <button type="button" class="btn small side-new" data-act="go-home">← 콘티로 돌아가기</button>
      <div class="side-h">보기</div>
      ${rows.map(([k, l, n]) => `<button type="button" class="side-item side-row${S.libView === k && !S.libTag ? ' on' : ''}" data-act="lib-view" data-arg="${k}"><span>${l}</span><span class="n">${n}</span></button>`).join('')}
      <div class="side-h">주제</div>
      <div class="side-tags">${tags.map((t) => `<button type="button" class="tag${S.libTag === t.name ? ' on' : ''}" data-act="lib-tag" data-arg="${esc(t.name)}" title="${t.n}곡">${esc(t.name)}</button>`).join('') || '<span class="muted">아직 없어요</span>'}</div>`;
  } else {
    body.innerHTML = `
      <button type="button" class="btn primary side-new" data-act="new-conti">＋ 새 콘티</button>
      <div class="side-h">지난 콘티</div>
      ${S.contis.length ? S.contis.map((c) => `<button type="button" class="side-item${S.conti && S.conti.id === c.id ? ' on' : ''}" data-act="open-conti" data-arg="${c.id}"><span class="t">${esc(c.title)}</span><span class="d">${fmtDate(c.date)} · ${esc(c.kind)} · ${c.count}곡</span></button>`).join('')
        : '<div class="side-empty">만든 콘티가 여기에 쌓여요.</div>'}`;
  }
  foot.innerHTML = `${scanLine()}<span>${esc(S.settings.folderLabel || '악보 폴더를 골라 주세요')}</span><span class="made">made by. Nevertheless_D</span>`;
}

// ---------------------------------------------------------------- 처음 켤 때

function setupHTML() {
  const p = S.scan || {};
  const has = !!S.settings.folder;
  const ai = S.settings.ai || {};
  if (!has) {
    return `<div class="setup-wrap"><div class="setup-l">
      <div class="brand">PraiseROAD</div>
      <h1 class="setup-h">악보 폴더를<br>알려 주세요</h1>
      <p class="setup-p">악보 그림(JPG · PNG)이 모여 있는 폴더를 고르면, 제목 · 키 · 코드 · 가사를 읽어 곡 목록을 만들어요. 인터넷 없이 이 맥 안에서만 읽어요.</p>
      <div><button type="button" class="btn primary big" data-act="choose-folder">악보 폴더 고르기</button></div>
      <p class="setup-p" style="font-size:13px">파일 이름 끝에 키를 적어 두면(예: 은혜C.jpg) 그 키를 그대로 써요.</p>
      <div class="grow"></div><span class="made">made by. Nevertheless_D</span>
    </div><div class="setup-r"></div></div>`;
  }
  const reading = p.state === 'reading' || p.state === 'listing';
  const tagging = p.state === 'tagging';
  const left = Math.max(0, (p.total || 0) - (p.done || 0));
  const secs = p.done && p.started ? ((Date.now() - p.started) / 1000 / p.done) * left : 0;
  const eta = secs > 90 ? `약 ${Math.round(secs / 60)}분 남음` : secs > 0 ? '곧 끝나요' : '';
  return `<div class="setup-wrap"><div class="setup-l">
    <div class="brand">PraiseROAD</div>
    <h1 class="setup-h">${tagging ? '주제를 다듬고<br>있어요' : p.state === 'done' ? '악보를 모두<br>읽었어요' : '악보를 한 장씩<br>읽고 있어요'}</h1>
    <p class="setup-p">${tagging ? '맥 안의 AI가 곡마다 가사를 읽고 주제와 빠르기를 정해요. 지금도 콘티를 만들 수 있어요.' : '제목, 키, 코드, 가사를 읽어 곡 목록을 만들어요. 인터넷 없이 이 맥 안에서만 읽고, 처음 한 번만 오래 걸려요. 그동안 다른 일을 해도 돼요.'}</p>
    <div class="prog">
      <div class="row"><span>${tagging ? `${p.done || 0} / ${p.total || 0}곡` : `${p.done || 0} / ${p.total || 0}장`}</span><span class="muted">${esc(eta)}</span></div>
      <div class="bar"><i style="width:${pct(p)}%"></i></div>
      <div class="muted" style="font-size:13px">${p.current ? (tagging ? '지금 보는 곡 · ' : '지금 읽는 악보 · ') + esc(p.current) : p.state === 'listing' ? '악보 폴더를 살펴보는 중…' : '&nbsp;'}</div>
    </div>
    <div class="stats">
      <div class="stat"><div class="n">${p.ok || 0}</div><div class="l">잘 읽음</div></div>
      <div class="stat"><div class="n warn">${p.check || 0}</div><div class="l">확인 필요</div></div>
      <div class="stat"><div class="n">${p.merged || 0}</div><div class="l">여러 장 묶음</div></div>
    </div>
    ${p.error ? `<div class="notice warn">${esc(p.error)}</div>` : ''}
    <div class="grow" style="flex:1"></div>
    <div class="actions">
      ${reading ? '<button type="button" class="btn" data-act="scan-pause">잠시 멈추기</button><span class="muted" style="font-size:12px">멈춰도 읽은 곡은 그대로 남아요</span>'
        : `<button type="button" class="btn primary" data-act="go-home">콘티 만들러 가기</button>`}
    </div>
  </div>
  <div class="setup-r">
    <div class="card"><div class="h">악보 폴더</div>
      <div style="display:flex;justify-content:space-between;align-items:center;gap:12px"><span style="font-size:15px">${esc(S.settings.folderLabel)}</span><button type="button" class="btn small" data-act="choose-folder">다른 폴더</button></div>
      <div class="muted" style="font-size:12px">새 악보를 넣으면 다음에 켤 때 그 악보만 읽어요</div></div>
    <div class="card"><div class="h">방금 읽은 곡</div>
      ${(p.recent || []).length ? p.recent.map((r) => `<div class="recent-row"><span class="t">${esc(r.title)}</span><span class="k">${esc(r.key)}</span><span class="n${r.warn ? ' warn' : ''}">${esc(r.note)}</span></div>`).join('') : '<div class="muted" style="font-size:13px">곧 여기에 나와요</div>'}
    </div>
    ${ai.available ? `<div class="ai-note">${sparkle()}<span>맥 안의 AI(Apple Intelligence)가 켜져 있어서, 주제와 콘티 설명을 더 잘 만들 수 있어요.</span></div>`
      : `<div class="card"><div class="h">맥 안의 AI</div><div class="muted" style="font-size:13px">${esc(ai.reason || '확인하는 중이에요')} — 그래도 가사 낱말로 주제를 찾아 콘티를 만들어요.</div></div>`}
    <div class="grow" style="flex:1"></div>
    <div class="made" style="text-align:right">made by. Nevertheless_D</div>
  </div></div>`;
}
function sparkle() {
  return '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true"><path d="M12 3l2.5 5.5L20 11l-5.5 2.5L12 19l-2.5-5.5L4 11l5.5-2.5z"/></svg>';
}

// ---------------------------------------------------------------- 콘티 만들기

function homeHTML() {
  const f = S.form;
  if (!f.date) f.date = nextSunday();
  const kinds = ['주일 예배', '청년 예배', '수요 예배', '금요 기도회', '새벽 예배'];
  return `<section class="form-col">
      <div class="field"><label for="topic">이번 예배의 주제</label>
        <textarea id="topic" class="textarea" data-f="topic" placeholder="예) 감사와 은혜 — 지나온 모든 순간이 주의 은혜였음을 고백하는 예배">${esc(f.topic)}</textarea></div>
      <div class="field"><label for="verse">본문 말씀 <span class="sub">(없어도 돼요)</span></label>
        <input id="verse" class="input" data-f="verse" value="${esc(f.verse)}" placeholder="예) 시편 100:4"></div>
      <div class="field"><div class="label">곡 수</div>
        <div class="seg" role="group" aria-label="곡 수">${[4, 5, 6].map((n) => `<button type="button" class="${f.count === n ? 'on' : ''}" data-act="count" data-arg="${n}" aria-pressed="${f.count === n}">${n}곡</button>`).join('')}</div></div>
      <div class="two">
        <div class="field"><label for="kind">예배</label><select id="kind" class="select" data-f="kind">${kinds.map((k) => `<option${k === f.kind ? ' selected' : ''}>${k}</option>`).join('')}</select></div>
        <div class="field"><label for="date">날짜</label><input id="date" type="date" class="input" data-f="date" value="${esc(f.date)}"></div>
      </div>
      <div class="grow"></div>
      <button type="button" class="btn primary big" data-act="make"${S.making ? ' disabled' : ''}>${S.making ? '만드는 중…' : S.conti ? '이 주제로 다시 만들기' : '콘티 만들기'}</button>
    </section>
    <main class="result"><div class="result-in">${resultHTML()}</div></main>`;
}

function resultHTML() {
  if (S.making) {
    return `<div class="empty"><div class="loading"><span class="spin"></span>${S.settings.ai && S.settings.ai.available && S.settings.useAI ? '맥 안의 AI와 함께 곡을 고르는 중이에요…' : '주제에 맞는 곡을 고르는 중이에요…'}</div></div>`;
  }
  const c = S.conti;
  if (!c) {
    const n = S.lib ? S.lib.counts.all : (S.scan.songs || 0);
    return `<div class="empty">
      <h2>주제를 적으면<br>콘티를 만들어 드려요</h2>
      <p>라이브러리의 ${n}곡 가운데 주제와 가사가 닿는 곡을 골라, 빠르기와 키가 자연스럽게 이어지도록 순서를 짜요. 만든 뒤에는 곡을 바꾸거나 끌어서 순서를 바꿀 수 있어요.</p>
    </div>`;
  }
  const keys = c.songs.map((s) => s.key);
  return `
    <div style="display:flex;flex-direction:column;gap:4px">
      <div class="meta">${fmtDate(c.date)} ${esc(c.kind)} · ${c.songs.length}곡 · 약 ${c.minutes}분${c.ai ? ' · 맥 안의 AI와 함께' : ''}</div>
      <input class="c-title" data-act="title" value="${esc(c.title)}" aria-label="콘티 제목 (눌러서 고치기)" title="눌러서 제목 고치기">
      <div class="keyflow" aria-label="키 흐름">${keys.map((k, i) => `<span>${esc(key(k) || '?')}</span>${i < keys.length - 1 ? '<span class="arr">→</span>' : ''}`).join('')}</div>
    </div>
    <div class="songs" id="songs">${c.songs.map((s, i) => songHTML(s, i)).join('')}</div>
    <div class="actions">
      <button type="button" class="btn primary" data-act="pdf">악보 한 파일로 저장 (PDF)</button>
      <button type="button" class="btn" data-act="copy">순서지 복사</button>
      <button type="button" class="btn" data-act="remake">다시 만들기</button>
      <span class="hint">곡을 끌어서 순서를 바꿀 수 있어요 · <button type="button" class="link" data-act="delete-conti">이 콘티 지우기</button></span>
    </div>`;
}

function songHTML(s, i) {
  const vers = (s.versions || []).length ? ` · 다른 키 ${s.versions.map(esc).join(', ')}` : '';
  const alts = S.alts && S.alts.index === i ? altsHTML() : '';
  return `<div class="song enter" draggable="true" data-i="${i}" style="animation-delay:${Math.min(i, 8) * 35}ms">
      <div class="role">${esc(s.role)}</div>
      <div class="body">
        <div class="line1"><button type="button" class="title" data-act="view-sheet" data-arg="${s.id}" title="악보 보기">${esc(s.title)}</button>
          <span class="badge">${esc(key(s.key) || '키?')}</span><span class="muted" style="font-size:12px">${esc(s.feelText)}${vers}</span></div>
        <div class="why">${esc(s.why)}</div>
        ${s.link ? `<div class="link-note"><b>${esc(s.link)}</b> · ${esc(s.linkNote)}</div>` : ''}
      </div>
      <div class="chords">${esc(s.chords)}</div>
      <div class="tools"><button type="button" class="btn small" data-act="alts" data-arg="${i}">다른 곡</button></div>
    </div>${alts}`;
}

function altsHTML() {
  const a = S.alts;
  return `<div class="alts" data-alts>
    <input class="input" data-act="alts-q" placeholder="제목이나 가사로 찾기" value="${esc(a.q || '')}" aria-label="다른 곡 찾기">
    ${a.loading ? '<div class="loading" style="padding:6px 8px"><span class="spin"></span>고르는 중…</div>'
      : (a.items || []).map((x) => `<button type="button" class="alt" data-act="alt-pick" data-arg="${x.id}"><span class="t">${esc(x.title)}</span><span class="badge">${esc(x.key || '?')}</span><span class="n">${esc(x.note)}</span></button>`).join('') || '<div class="muted" style="padding:6px 8px;font-size:13px">맞는 곡이 없어요</div>'}
  </div>`;
}

async function makeConti(remake) {
  const f = S.form;
  if (!f.topic.trim()) { toast('이번 예배의 주제를 적어 주세요', { err: true }); $('#topic') && $('#topic').focus(); return; }
  S.making = true; render();
  try {
    const body = { topic: f.topic, verse: f.verse, count: f.count, kind: f.kind, date: f.date };
    if (remake && S.conti) { body.id = S.conti.id; body.exclude = S.conti.songs.map((s) => s.id); }
    const r = await api('/api/conti/make', body);
    S.conti = r.conti;
    await loadContis();
  } catch (e) { toast(e.message, { err: true }); }
  S.making = false; render();
}

async function saveOrder(order) {
  try {
    const r = await api('/api/conti/save', { id: S.conti.id, order, roles: S.conti.songs.map((s) => s.role) });
    S.conti = r.conti; render();
  } catch (e) { toast(e.message, { err: true }); }
}

async function loadAlts() {
  const a = S.alts; if (!a) return;
  a.loading = true; renderSongsOnly();
  try {
    const r = await api('/api/conti/alternatives', { id: S.conti.id, index: a.index, q: a.q || '' });
    if (S.alts === a) { a.items = r.items; a.loading = false; renderSongsOnly(); }
  } catch (e) { a.loading = false; toast(e.message, { err: true }); }
}
function renderSongsOnly() {
  const el = $('#songs');
  if (!el) return render();
  const q = $('[data-act="alts-q"]');
  const hadFocus = q && document.activeElement === q;
  const pos = hadFocus ? q.selectionStart : 0;
  el.innerHTML = S.conti.songs.map((s, i) => songHTML(s, i)).join('');
  $$('.song', el).forEach((x) => x.classList.remove('enter'));
  const nq = $('[data-act="alts-q"]');
  if (nq && (hadFocus || !q)) { nq.focus(); nq.setSelectionRange(pos || nq.value.length, pos || nq.value.length); }
}

function orderText(c) {
  const lines = [`${fmtDate(c.date)} ${c.kind} — ${c.title}`];
  c.songs.forEach((s, i) => lines.push(`${i + 1}. ${s.title} (${key(s.key) || '?'}) · ${s.role}`));
  if (c.verse) lines.push(`본문: ${c.verse}`);
  return lines.join('\n');
}
async function copyText(t) {
  try { await navigator.clipboard.writeText(t); return true; } catch (e) {
    const ta = document.createElement('textarea'); ta.value = t; document.body.appendChild(ta); ta.select();
    const ok = document.execCommand('copy'); ta.remove(); return ok;
  }
}

// ---------------------------------------------------------------- 라이브러리

function filteredSongs() {
  if (!S.lib) return [];
  let xs = S.lib.songs;
  if (S.libTag) xs = xs.filter((s) => (s.themes || []).includes(S.libTag));
  else if (S.libView === 'check') xs = xs.filter((s) => s.status === 'check');
  else if (S.libView === 'multi') xs = xs.filter((s) => s.versions > 0);
  else if (S.libView === 'hymn') xs = xs.filter((s) => s.hymn > 0);
  const q = S.libQuery.trim().toLowerCase().replace(/\s+/g, '');
  if (q) xs = xs.filter((s) => s.q.includes(q));
  return xs;
}

function libraryHTML() {
  if (!S.lib) return '<div class="empty" style="padding:48px"><div class="loading"><span class="spin"></span>곡 목록을 불러오는 중…</div></div>';
  const xs = filteredSongs();
  const label = S.libTag ? `주제 ‘${S.libTag}’` : { all: '모든 곡', check: '확인이 필요한 곡', multi: '여러 키 버전이 있는 곡', hymn: '찬송가' }[S.libView];
  const shown = xs.slice(0, 400);
  return `<section class="lib-list">
      <div class="lib-search"><input class="input" data-act="lib-q" type="search" placeholder="제목 · 가사 · 코드로 찾기" value="${esc(S.libQuery)}" aria-label="곡 찾기"></div>
      <div class="lib-count">${esc(label)} ${xs.length}곡${S.libQuery ? ` · ‘${esc(S.libQuery)}’` : ''}</div>
      <div class="lib-rows" id="libRows">${shown.map(libRowHTML).join('') || '<div class="side-empty" style="padding:16px">맞는 곡이 없어요</div>'}</div>
    </section>
    <main class="detail" id="detail">${detailHTML()}</main>`;
}
function libRowHTML(s) {
  const sub = [s.hymn ? `찬송가 ${s.hymn}장` : '', s.composer, s.pages > 1 ? `${s.pages}장` : '', s.versions ? `다른 키 ${s.versions}개` : '', (s.themes || []).slice(0, 2).join(' · ')].filter(Boolean).join(' · ');
  return `<button type="button" class="lib-row${S.libSel === s.id ? ' on' : ''}" data-act="lib-pick" data-arg="${s.id}">
    <span class="b"><span class="t" style="display:block">${esc(s.title)}</span><span class="s" style="display:block">${esc(sub || FEEL[s.feel] || '')}</span></span>
    <span class="k">${esc(key(s.key) || '?')}</span>${s.status === 'check' ? '<span class="warn-badge">확인 필요</span>' : ''}</button>`;
}

function detailHTML() {
  const d = S.song;
  if (!d) {
    return `<div class="empty"><h2>곡을 고르면<br>읽은 내용을 보여 드려요</h2><p>악보에서 읽은 키 · 코드 · 가사 · 주제를 확인하고 고칠 수 있어요. 고친 내용은 콘티를 만들 때 바로 쓰여요.</p></div>`;
  }
  const s = d.song;
  const e = S.songEdit;
  const notes = s.status === 'check' && (s.notes || []).length ? `<div class="notice warn">${esc(s.notes.join(' · '))} — 악보와 비교해서 고쳐 주세요</div>`
    : s.nameKey && s.sheetKey && s.nameKey.replace('m', '') && s.status !== 'check' ? `<div class="notice">파일 이름의 키(${esc(key(s.nameKey))})와 코드로 짐작한 키(${esc(key(s.sheetKey))})가 같아요</div>`
    : s.status === 'confirmed' ? '<div class="notice">확인한 곡이에요</div>' : '';
  const meta = [s.composer, s.hymn ? `찬송가 ${s.hymn}장` : '', s.tempo ? `♩=${s.tempo}` : '', `${s.files.length}장`].filter(Boolean).join(' · ');
  const vers = (d.versions || []).map((v) => `<button type="button" class="tag" data-act="lib-pick" data-arg="${v.id}">${esc(key(v.key) || '?')}</button>`).join(' ');
  return `<div class="sheet-col">
      ${s.files.map((f, i) => `<button type="button" class="sheet-thumb" data-act="view-sheet" data-arg="${s.id}" aria-label="악보 크게 보기"><img src="/api/sheet?id=${s.id}&p=${i}&t=${T}" alt="${esc(s.title)} 악보 ${i + 1}쪽" loading="lazy"></button>`).join('')}
      <div class="muted" style="font-size:12px">${esc(d.files.join(', '))} · 누르면 크게 보여요</div>
    </div>
    <div class="d-col">
      <div><h1 class="d-title">${esc(e.title)}</h1><div class="meta">${esc(meta)}</div></div>
      ${notes}
      <div class="grid2">
        <label class="k" for="e-title">제목</label><input id="e-title" class="input" data-e="title" value="${esc(e.title)}">
        <label class="k" for="e-key">키</label><div style="display:flex;gap:8px;align-items:center"><input id="e-key" class="input" data-e="key" value="${esc(key(e.key))}" style="width:90px" placeholder="예) G"><span class="muted" style="font-size:13px">${vers ? '다른 키 버전 ' + vers : '다른 키 버전 없음'}</span></div>
        <label class="k" for="e-chords">코드</label><input id="e-chords" class="input" data-e="chords" value="${esc(e.chords)}" style="font-variant-numeric:tabular-nums">
        <span class="k">빠르기</span><div class="seg" style="max-width:280px">${['fast', 'mid', 'slow'].map((k) => `<button type="button" class="${e.feel === k ? 'on' : ''}" data-act="e-feel" data-arg="${k}">${FEEL[k]}</button>`).join('')}</div>
        <span class="k">주제</span><div class="chips">${themeChips(e.themes)}</div>
      </div>
      <div class="field" style="flex:1;min-height:0"><label for="e-lyrics" class="k" style="color:var(--text-2);font-weight:400">가사 (읽은 그대로 · 고칠 수 있어요)</label>
        <textarea id="e-lyrics" class="textarea lyrics" data-e="lyrics">${esc(e.lyrics)}</textarea></div>
      <div class="actions">
        <button type="button" class="btn primary" data-act="song-confirm">${S.songDirty ? '고친 내용 저장' : '맞게 읽었어요'}</button>
        <button type="button" class="btn" data-act="song-reread">이 악보 다시 읽기</button>
      </div>
    </div>`;
}
const ALL_THEMES = ['감사', '은혜', '십자가', '보혈', '성령', '회개', '소망', '천국', '사랑', '경배', '결단', '평안', '믿음', '기도', '기쁨', '인도', '치유', '복음', '교회', '성탄', '부활', '창조'];
function themeChips(sel) {
  const on = new Set(sel);
  const show = S.showAllThemes ? ALL_THEMES : ALL_THEMES.filter((t) => on.has(t));
  return show.map((t) => `<button type="button" class="tag${on.has(t) ? ' on' : ''}" data-act="e-theme" data-arg="${t}" aria-pressed="${on.has(t)}">${t}</button>`).join('')
    + (S.showAllThemes ? '' : '<button type="button" class="tag" data-act="e-more" style="border-style:dashed">＋ 주제 고르기</button>');
}

async function pickSong(id) {
  if (S.songDirty && !confirm('고친 내용을 저장하지 않았어요. 다른 곡으로 넘어갈까요?')) return;
  S.libSel = id;
  try {
    const r = await api('/api/song?id=' + encodeURIComponent(id));
    setSong(r);
  } catch (e) { toast(e.message, { err: true }); }
}
function setSong(r) {
  S.song = r;
  const s = r.song;
  S.songEdit = { title: s.title, key: s.key || '', chords: (s.chords || []).join(' '), feel: s.feel || 'mid', themes: [...(s.themes || [])], lyrics: (s.lyrics || []).join('\n') };
  S.songDirty = false;
  S.showAllThemes = false;
  if (S.screen === 'library') {
    $$('.lib-row').forEach((x) => x.classList.toggle('on', x.dataset.arg === S.libSel));
    $('#detail').innerHTML = detailHTML();
  }
}
function refreshDetail() {
  const el = $('#detail');
  if (!el) return;
  const st = el.scrollTop;
  el.innerHTML = detailHTML();
  el.scrollTop = st;
}

async function saveSong(confirmIt) {
  const e = S.songEdit;
  try {
    const r = await api('/api/song/save', { id: S.song.song.id, title: e.title, key: e.key.replace('♭', 'b').replace('♯', '#'), feel: e.feel, themes: e.themes, chords: e.chords, lyrics: e.lyrics, confirm: confirmIt });
    S.song.song = r.song; setSong(S.song);
    toast(confirmIt ? '확인했어요' : '저장했어요');
    const i = S.lib.songs.findIndex((x) => x.id === r.song.id);
    if (i >= 0) Object.assign(S.lib.songs[i], { title: r.song.title, key: r.song.key, feel: r.song.feel, themes: r.song.themes, status: r.song.status });
    const row = $(`.lib-row[data-arg="${r.song.id}"]`);
    if (row && i >= 0) row.outerHTML = libRowHTML(S.lib.songs[i]);
    loadLibraryQuiet();
  } catch (err) { toast(err.message, { err: true }); }
}
async function loadLibraryQuiet() {
  try { S.lib = await api('/api/library'); renderSide(); } catch (e) { /* 다음에 */ }
}

// ---------------------------------------------------------------- 겹쳐 뜨는 창

function openOverlay(html) {
  const o = $('#overlay');
  o.innerHTML = html; o.hidden = false;
  const f = $('[autofocus], button, input', o); f && f.focus();
}
function closeOverlay() { const o = $('#overlay'); o.hidden = true; o.innerHTML = ''; }

async function viewSheet(id) {
  try {
    const r = await api('/api/song?id=' + encodeURIComponent(id));
    const s = r.song;
    openOverlay(`<div class="viewer" role="dialog" aria-label="${esc(s.title)} 악보">
      <div class="viewer-h"><span class="t">${esc(s.title)}</span><span class="badge">${esc(key(s.key) || '?')}</span>
        <button type="button" class="btn small" data-act="lib-open" data-arg="${s.id}">라이브러리에서 보기</button>
        <button type="button" class="btn small" data-act="close" autofocus>닫기</button></div>
      <div class="viewer-b">${s.files.map((f, i) => `<img src="/api/sheet?id=${s.id}&p=${i}&t=${T}" alt="${esc(s.title)} 악보 ${i + 1}쪽">`).join('')}</div>
    </div>`);
  } catch (e) { toast(e.message, { err: true }); }
}

function settingsHTML() {
  const s = S.settings;
  const u = S.update || {};
  const ai = s.ai || {};
  let upd = `버전 ${esc(s.build)}`;
  let updSub = '새 버전이 나오면 앱이 알아서 받아요';
  let updBtn = '<button type="button" class="btn small" data-act="update-check">업데이트 확인</button>';
  if (u.status === 'checking') updSub = '확인하는 중…';
  else if (u.status === 'uptodate') updSub = '새 버전이 나오면 앱이 알아서 받아요 · 지금이 최신이에요';
  else if (u.status === 'available' && u.latest) { updSub = `새 버전 ${esc(u.latest.version)}이 있어요`; updBtn = '<button type="button" class="btn small primary" data-act="update-install">받기</button>'; }
  else if (u.status === 'downloading' || u.status === 'installing') updSub = `새 버전을 받는 중 · ${Math.round((u.progress || 0) * 100)}%`;
  else if (u.status === 'ready') { updSub = `새 버전 ${esc(u.installed)}이 준비됐어요`; updBtn = '<button type="button" class="btn small primary" data-act="update-restart">다시 열기</button>'; }
  else if (u.status === 'error') updSub = '업데이트를 확인하지 못했어요 · 인터넷 연결을 확인해 주세요';
  const rb = u.canRollback ? `<div class="grow-row"><div class="b"><div class="t">이전 버전으로 되돌리기</div><div class="s">새 버전에 문제가 있으면 ${esc(u.backupVersion)}로 돌아가요</div></div><button type="button" class="btn small" data-act="update-rollback">되돌리기</button></div>` : '';
  return `<div class="sheet" role="dialog" aria-label="설정">
    <h2>설정</h2>
    <div class="group">
      <div class="grow-row"><div class="b"><div class="t">악보 폴더</div><div class="s">${esc(s.folderLabel || '아직 고르지 않았어요')} · ${S.lib ? S.lib.counts.all : (S.scan.songs || 0)}곡</div></div><button type="button" class="btn small" data-act="choose-folder">바꾸기</button></div>
      <div class="grow-row"><div class="b"><div class="t">켤 때 새 악보 찾기</div><div class="s">폴더에 새로 넣은 악보만 읽어요</div></div><input type="checkbox" data-set="scanOnLaunch" aria-label="켤 때 새 악보 찾기"${s.scanOnLaunch ? ' checked' : ''}></div>
      <div class="grow-row"><div class="b"><div class="t">악보 모두 다시 읽기</div><div class="s">고친 곡은 그대로 두고 나머지를 처음부터 읽어요</div></div><button type="button" class="btn small" data-act="scan-full">다시 읽기</button></div>
      <div class="grow-row"><div class="b"><div class="t">맥 안의 AI 쓰기</div><div class="s">${ai.available ? 'Apple Intelligence · 켜져 있음 · 인터넷 없이 무료' : esc(ai.reason || '이 맥에서는 쓸 수 없어요') + ' · 가사 낱말로 주제를 찾아요'}</div></div><input type="checkbox" data-set="useAI" aria-label="맥 안의 AI 쓰기"${s.useAI ? ' checked' : ''}${ai.available ? '' : ' disabled'}></div>
    </div>
    <div class="group">
      <div class="grow-row"><div class="b"><div class="t">콘티 기본 곡 수</div></div><select class="select" data-set="defaultCount" aria-label="콘티 기본 곡 수">${[3, 4, 5, 6, 7].map((n) => `<option value="${n}"${s.defaultCount === n ? ' selected' : ''}>${n}곡</option>`).join('')}</select></div>
      <div class="grow-row"><div class="b"><div class="t">최근 4주에 부른 곡은 덜 고르기</div><div class="s">같은 곡이 자주 겹치지 않게 해요</div></div><input type="checkbox" data-set="avoidRecent" aria-label="최근 부른 곡 덜 고르기"${s.avoidRecent ? ' checked' : ''}></div>
      <div class="grow-row"><div class="b"><div class="t">화면</div></div><select class="select" data-set="appearance" aria-label="화면 밝기">${[['system', '맥 설정 따르기'], ['light', '밝게'], ['dark', '어둡게']].map(([v, l]) => `<option value="${v}"${s.appearance === v ? ' selected' : ''}>${l}</option>`).join('')}</select></div>
    </div>
    <div class="group">
      <div class="grow-row"><div class="b"><div class="t">${upd}</div><div class="s">${updSub}</div></div>${updBtn}</div>
      ${rb}
      <div class="grow-row"><div class="b"><div class="t">문제가 생겼을 때</div><div class="s">진단 정보를 보내 주시면 고치기 쉬워요</div></div><button type="button" class="btn small" data-act="diag">진단 정보 보기</button></div>
    </div>
    <div class="sheet-foot"><span class="made">made by. Nevertheless_D</span><button type="button" class="btn primary" data-act="close">닫기</button></div>
  </div>`;
}
function openSettings() { openOverlay(settingsHTML()); }
function refreshSettings() { if (!$('#overlay').hidden && $('#overlay .sheet')) $('#overlay').innerHTML = settingsHTML(); }

// ---------------------------------------------------------------- 폴더 고르기

async function chooseFolder() {
  let path = '';
  if (bridge) {
    try {
      const r = await bridge.postMessage({ type: 'chooseFolder', start: S.settings.folder || '' });
      if (!r || r.canceled) return;
      path = r.path;
    } catch (e) { toast('폴더를 고르지 못했어요', { err: true }); return; }
  } else {
    path = prompt('악보 폴더 경로', S.settings.folder || '') || '';
    if (!path) return;
  }
  try {
    const r = await api('/api/folder', { path });
    S.settings = r.settings; S.lib = null;
    closeOverlay();
    S.scan = { state: 'listing' };
    go('setup', false);
    poll();
  } catch (e) { toast(e.message, { err: true }); }
}

// ---------------------------------------------------------------- 상태 따라가기

let pollT = 0, lastScan = '';
async function poll() {
  clearTimeout(pollT);
  try {
    const r = await api('/api/poll');
    const prev = S.scan.state;
    S.scan = r.scan || {};
    S.update = r.update;
    const busy = ['listing', 'reading', 'tagging'].includes(S.scan.state);
    const sig = JSON.stringify([S.scan.state, S.scan.done, S.scan.recent && S.scan.recent.length]);
    if (sig !== lastScan) {
      lastScan = sig;
      if (S.screen === 'setup') render(); else renderSide();
      if (busy && S.scan.done % 40 === 0 && S.scan.done) loadLibraryQuiet();
    }
    if (prev && prev !== S.scan.state && (S.scan.state === 'done' || S.scan.state === 'tagging' || S.scan.state === 'paused')) {
      await loadLibraryQuiet();
      if (S.screen === 'library') render();
      if (S.scan.state === 'done' && S.screen !== 'setup') toast(`악보를 모두 읽었어요 · ${S.scan.songs}곡`);
    }
    refreshSettings();
    pollT = setTimeout(poll, busy ? 1200 : 8000);
  } catch (e) { pollT = setTimeout(poll, 3000); }
}

// ---------------------------------------------------------------- 누르기 · 입력

document.addEventListener('click', async (ev) => {
  const t = ev.target.closest('[data-act]');
  if (ev.target.id === 'overlay') { closeOverlay(); return; }
  if (!t) return;
  const act = t.dataset.act, arg = t.dataset.arg;
  switch (act) {
    case 'go-home': go('home'); break;
    case 'go-library': go('library'); break;
    case 'open-settings': openSettings(); break;
    case 'close': closeOverlay(); break;
    case 'choose-folder': chooseFolder(); break;
    case 'new-conti': S.conti = null; S.form = { topic: '', verse: '', count: S.settings.defaultCount || 5, kind: '주일 예배', date: nextSunday() }; go('home'); render(); setTimeout(() => $('#topic') && $('#topic').focus(), 30); break;
    case 'open-conti': openConti(arg); break;
    case 'count': S.form.count = Number(arg); $$('.seg button[data-act="count"]').forEach((b) => { b.classList.toggle('on', b.dataset.arg === arg); b.setAttribute('aria-pressed', b.dataset.arg === arg); }); break;
    case 'make': makeConti(false); break;
    case 'remake': makeConti(true); break;
    case 'alts': {
      const i = Number(arg);
      S.alts = S.alts && S.alts.index === i ? null : { index: i, q: '', items: [], loading: true };
      renderSongsOnly(); if (S.alts) loadAlts(); break;
    }
    case 'alt-pick': {
      const order = S.conti.songs.map((s) => s.id); order[S.alts.index] = arg; S.alts = null; saveOrder(order); break;
    }
    case 'view-sheet': viewSheet(arg); break;
    case 'lib-open': closeOverlay(); S.libSel = arg; go('library'); if (!S.lib) await loadLibrary(); pickSong(arg); break;
    case 'pdf': {
      t.disabled = true; const old = t.textContent; t.textContent = '만드는 중…';
      try { const r = await api('/api/conti/pdf', { id: S.conti.id }); toast(`PDF를 저장했어요 · ${r.where} (${r.pages}쪽)`, { ms: 5000 }); } catch (e) { toast(e.message, { err: true }); }
      t.disabled = false; t.textContent = old; break;
    }
    case 'copy': if (await copyText(orderText(S.conti))) toast('순서지를 복사했어요 · 카톡이나 메모에 붙여 넣으세요'); else toast('복사하지 못했어요', { err: true }); break;
    case 'delete-conti':
      if (!confirm(`‘${S.conti.title}’ 콘티를 지울까요? 지우면 되돌릴 수 없어요.`)) break;
      try { await api('/api/conti/delete', { id: S.conti.id }); S.conti = null; await loadContis(); render(); toast('콘티를 지웠어요'); } catch (e) { toast(e.message, { err: true }); }
      break;
    case 'lib-view': S.libView = arg; S.libTag = ''; render(); break;
    case 'lib-tag': S.libTag = S.libTag === arg ? '' : arg; render(); break;
    case 'lib-pick': pickSong(arg); break;
    case 'e-feel': S.songEdit.feel = arg; S.songDirty = true; refreshDetail(); break;
    case 'e-theme': {
      const th = S.songEdit.themes; const i = th.indexOf(arg);
      if (i >= 0) th.splice(i, 1); else th.push(arg);
      S.songDirty = true; refreshDetail(); break;
    }
    case 'e-more': S.showAllThemes = true; refreshDetail(); break;
    case 'song-confirm': saveSong(true); break;
    case 'song-reread': {
      t.disabled = true; t.textContent = '읽는 중…';
      try { const r = await api('/api/song/reread', { id: S.song.song.id }); S.song.song = r.song; setSong(S.song); toast('다시 읽었어요'); loadLibraryQuiet(); } catch (e) { toast(e.message, { err: true }); t.disabled = false; t.textContent = '이 악보 다시 읽기'; }
      break;
    }
    case 'scan-pause': await api('/api/scan', { pause: true }).catch(() => {}); poll(); break;
    case 'scan-resume': await api('/api/scan', {}).catch((e) => toast(e.message, { err: true })); poll(); break;
    case 'scan-full':
      if (!confirm('악보를 모두 처음부터 다시 읽을까요? 직접 고친 곡은 그대로 남아요.')) break;
      await api('/api/scan', { full: true }).catch((e) => toast(e.message, { err: true })); closeOverlay(); go('setup'); poll(); break;
    case 'update-check': S.update = { ...(S.update || {}), status: 'checking' }; refreshSettings(); try { S.update = await api('/api/update/check', {}); } catch (e) { /* 아래 표시 */ } refreshSettings(); break;
    case 'update-install': await api('/api/update/install', {}).catch((e) => toast(e.message, { err: true })); poll(); break;
    case 'update-restart': await api('/api/update/restart', {}).catch((e) => toast(e.message, { err: true })); break;
    case 'update-rollback':
      if (!confirm('이전 버전으로 되돌릴까요?')) break;
      try { await api('/api/update/rollback', {}); toast('되돌렸어요 · 앱을 다시 열어 주세요'); } catch (e) { toast(e.message, { err: true }); }
      break;
    case 'diag': window.open('/diag', '_blank'); break;
  }
});

document.addEventListener('input', (ev) => {
  const el = ev.target;
  if (el.dataset.f) { S.form[el.dataset.f] = el.value; return; }
  if (el.dataset.e) { S.songEdit[el.dataset.e] = el.value; if (!S.songDirty) { S.songDirty = true; const b = $('[data-act="song-confirm"]'); if (b) b.textContent = '고친 내용 저장'; } return; }
  if (el.dataset.act === 'lib-q') {
    S.libQuery = el.value;
    clearTimeout(PR.qT);
    PR.qT = setTimeout(() => {
      const xs = filteredSongs();
      $('#libRows').innerHTML = xs.slice(0, 400).map(libRowHTML).join('') || '<div class="side-empty" style="padding:16px">맞는 곡이 없어요</div>';
      $('.lib-count').textContent = `${xs.length}곡${S.libQuery ? ` · ‘${S.libQuery}’` : ''}`;
    }, 120);
    return;
  }
  if (el.dataset.act === 'alts-q') { S.alts.q = el.value; clearTimeout(PR.aT); PR.aT = setTimeout(loadAlts, 250); }
});

document.addEventListener('change', async (ev) => {
  const el = ev.target;
  if (el.dataset.set) {
    const k = el.dataset.set;
    const v = el.type === 'checkbox' ? el.checked : k === 'defaultCount' ? Number(el.value) : el.value;
    try { S.settings = await api('/api/settings', { [k]: v }); applyTheme(); if (k === 'defaultCount' && !S.conti) { S.form.count = Math.min(6, Math.max(4, v)); } } catch (e) { toast(e.message, { err: true }); }
    return;
  }
  if (el.dataset.act === 'title' && S.conti) {
    const title = el.value.trim();
    if (!title) { el.value = S.conti.title; return; }
    try { const r = await api('/api/conti/save', { id: S.conti.id, title }); S.conti = r.conti; await loadContis(); renderSide(); renderHead(); } catch (e) { toast(e.message, { err: true }); }
  }
});

// ---------------------------------------------------------------- 끌어서 순서 바꾸기

let dragI = -1;
document.addEventListener('dragstart', (e) => {
  const row = e.target.closest && e.target.closest('.song');
  if (!row) return;
  dragI = Number(row.dataset.i);
  e.dataTransfer.effectAllowed = 'move';
  e.dataTransfer.setData('text/x-praiseroad', String(dragI));
  requestAnimationFrame(() => row.classList.add('dragging'));
});
document.addEventListener('dragover', (e) => {
  const row = e.target.closest && e.target.closest('.song');
  if (dragI < 0 || !row) return;
  e.preventDefault();
  $$('.song').forEach((x) => x.classList.remove('drop-before', 'drop-after'));
  const r = row.getBoundingClientRect();
  row.classList.add(e.clientY < r.top + r.height / 2 ? 'drop-before' : 'drop-after');
});
document.addEventListener('drop', (e) => {
  const row = e.target.closest && e.target.closest('.song');
  if (dragI < 0 || !row) return;
  e.preventDefault();
  const to0 = Number(row.dataset.i);
  const after = row.classList.contains('drop-after');
  const ids = S.conti.songs.map((s) => s.id);
  const [moved] = ids.splice(dragI, 1);
  let to = to0 + (after ? 1 : 0);
  if (dragI < to) to--;
  ids.splice(to, 0, moved);
  dragI = -1;
  if (ids.join() !== S.conti.songs.map((s) => s.id).join()) saveOrder(ids); else render();
});
document.addEventListener('dragend', () => { dragI = -1; $$('.song').forEach((x) => x.classList.remove('dragging', 'drop-before', 'drop-after')); });

// ---------------------------------------------------------------- 단축키 (⌫ · ⌘[ = 뒤로, ⌘, = 설정, Esc = 닫기)

document.addEventListener('keydown', (e) => {
  const cmd = e.metaKey || e.ctrlKey;
  const tg = e.target;
  const typing = tg && (tg.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(tg.tagName));
  if (e.key === 'Escape') { if (!$('#overlay').hidden) { e.preventDefault(); closeOverlay(); } else if (S.alts) { S.alts = null; renderSongsOnly(); } return; }
  if (cmd && e.key === ',') { e.preventDefault(); openSettings(); return; }
  if (cmd && e.key === '[') { e.preventDefault(); back(); return; }
  if (e.key === 'Backspace' && !cmd && !e.altKey && !typing && !e.isComposing && $('#overlay').hidden && !S.alts) {
    if (back()) e.preventDefault();
  }
});

// 맥 앱 껍데기(Swift)가 메뉴 · 도구 막대 단추를 누르면 불러요
PR.native = (name, data) => {
  if (name !== 'menu') return;
  const a = data && data.action;
  if (a === 'settings') openSettings();
  else if (a === 'library') { closeOverlay(); go('library'); }
  else if (a === 'home') { closeOverlay(); go('home'); }
  else if (a === 'new') { closeOverlay(); $('[data-act="new-conti"]') ? $('[data-act="new-conti"]').click() : go('home'); }
};

function afterRender() {
  // 툴팁에 단축키 안내
  $$('[data-act="go-home"]').forEach((b) => { b.title = '콘티로 돌아가기 (⌫)'; });
}

// ---------------------------------------------------------------- 시작

async function start() {
  try {
    await loadSettings();
    await loadContis();
    const r = await api('/api/poll');
    S.scan = r.scan || {}; S.update = r.update;
    S.form.count = S.settings.defaultCount >= 4 && S.settings.defaultCount <= 6 ? S.settings.defaultCount : 5;
    const smoke = (S.settings.ui || {}).smoke;
    if (!S.settings.folder || ((S.scan.songs || 0) === 0 && ['listing', 'reading'].includes(S.scan.state))) S.screen = 'setup';
    else S.screen = 'home';
    render();
    loadLibraryQuiet();
    if (smoke) runSmoke(smoke);
    poll();
  } catch (e) {
    view.innerHTML = `<div class="empty" style="padding:48px"><h2>앱을 준비하지 못했어요</h2><p>${esc(e.message)}</p></div>`;
  }
}

// 맥 빌드 서버 시험용: settings.ui.smoke 대로 화면을 열어요
async function runSmoke(sm) {
  await new Promise((r) => setTimeout(r, 400));
  if (sm.screen === 'library') { go('library'); await loadLibrary(); if (S.lib && S.lib.songs.length) await pickSong(S.lib.songs[0].id); }
  else if (sm.screen === 'conti') { S.form.topic = sm.topic || '감사와 은혜'; S.form.verse = sm.verse || ''; go('home'); await makeConti(false); }
  else if (sm.screen === 'settings') openSettings();
  else if (sm.screen === 'setup') go('setup');
}

start();
