async function generate(triggerId) {
  const btn = document.getElementById(triggerId || 'generate') || document.getElementById('btnMagic');
  if (btn) { btn.disabled = true; btn.textContent = btn.id === 'btnMagic' ? '生成中…' : 'Generating…'; }
  const src = document.getElementById('voiceSource').value;
  if (src === 'clone' && !cloneReady) {
    if (btn) { btn.disabled = false; btn.textContent = btn.id === 'btnMagic' ? '施展魔法（生成音频）' : 'Generate Audio'; }
    alert('你的声音尚未训练成功，请到采集页完成训练后再生成');
    return;
  }
  const select = src === 'clone' ? document.getElementById('voiceCloneSelect') : document.getElementById('voiceSelect');
  const voice = select.value.trim();
  const payload = {
    text: document.getElementById('text').value,
    voice_type: voice,
    speed: parseFloat(document.getElementById('speed').value),
    encoding: 'wav'
  };
  try {
    const res = await fetch('/api/tts', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload)
    });
    if (!res.ok) throw new Error(await res.text());
    const chars = parseInt(res.headers.get('X-Chars') || '0', 10);
    const cost = parseInt(res.headers.get('X-Cost-Cents') || '0', 10);
    const buf = await res.arrayBuffer();
    const blob = new Blob([buf], { type: 'audio/wav' });
    const url = URL.createObjectURL(blob);
    const audio = document.getElementById('audio');
    audio.src = url; audio.play();
    const select = document.getElementById('voiceSource').value === 'clone' ? document.getElementById('voiceCloneSelect') : document.getElementById('voiceSelect');
    const label = select.options[select.selectedIndex] ? (select.options[select.selectedIndex].textContent.split(' (')[0]) : '';
    const speedVal = document.getElementById('speed').value + 'x';
    const pv = document.getElementById('playerVoice'); if (pv) pv.textContent = label || '音色';
    const ps = document.getElementById('playerSpeed'); if (ps) ps.textContent = '语速 ' + speedVal;
    const pc = document.getElementById('playerChars'); if (pc) pc.textContent = '字数 ' + (chars || document.getElementById('text').value.length);
    const pk = document.getElementById('playerCost'); if (pk) pk.textContent = '费用 ' + (cost/100).toFixed(2) + '元';
    const pt = document.getElementById('playerText'); if (pt) pt.value = document.getElementById('text').value;
    const dl = document.getElementById('btnDownloadAudio'); if (dl) { dl.href = url; }
    lastAudioBlob = blob;
    lastAudioMeta = { label, speed: speedVal, chars, cost, text: document.getElementById('text').value };
  } catch (e) {
    alert('生成失败: ' + e.message);
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = btn.id === 'btnMagic' ? '施展魔法（生成音频）' : 'Generate Audio'; }
  }
}

function on(id, ev, fn) { const el = document.getElementById(id); if (el) el.addEventListener(ev, fn); }
on('generate','click', generate);

async function loadVoices() {
  try {
    const res = await fetch('/api/voices');
    if (!res.ok) throw new Error('无法加载音色配置');
    const data = await res.json();
    const presetSel = document.getElementById('voiceSelect');
    presetSel.innerHTML = '';
    (data.voices || []).forEach(v => {
      const opt = document.createElement('option');
      opt.value = v.voice_type;
      opt.textContent = v.name;
      presetSel.appendChild(opt);
    });
  } catch (e) {
    console.warn('load voices failed:', e);
  }
}

loadVoices();

async function loadCloneResources(me) {
  try {
    const res = await fetch('/api/clone_resources');
    if (!res.ok) throw new Error('无法加载复刻资源');
    const data = await res.json();
    const ttsSel = document.getElementById('voiceCloneSelect');
    const cloneSel = document.getElementById('cloneResourceSelect');
    ttsSel.innerHTML = '';
    cloneSel.innerHTML = '';
    cloneReady = false;
    (data.resources || []).forEach(r => {
      const displayName = (r.alias && r.alias !== r.voice_id) ? r.alias : r.voice_id;
      const text = `${displayName} (${r.status} / 剩余${r.remaining_uses} / 到期${r.expires_at})`;
      const allowTTS = (r.status === '训练成功' && r.remaining_uses > 0) && (!me || !me.clone_voice_id ? true : r.voice_id === me.clone_voice_id);
      if (allowTTS) {
        const opt1 = document.createElement('option');
        opt1.value = r.voice_id;
        opt1.textContent = text;
        ttsSel.appendChild(opt1);
        if (me && me.clone_voice_id && r.voice_id === me.clone_voice_id && r.status === '训练成功') {
          cloneReady = true;
        }
      }
    });
    if ((!ttsSel.options || ttsSel.options.length === 0) && me && me.clone_voice_id) {
      const id = me.clone_voice_id;
      const m = (data.resources || []).find(x=> x.voice_id===id);
      const displayName = m && m.alias ? m.alias : id;
      const opt = document.createElement('option');
      opt.value = id;
      opt.textContent = `${displayName} (未训练，请先采集)`;
      ttsSel.appendChild(opt);
    }
    const list = (data.resources || []).filter(r => {
      if (!me || !me.paid) return false;
      if (me.clone_voice_id) return r.voice_id === me.clone_voice_id;
      return r.status === '未上传数据';
    });
    list.forEach(r => {
      const displayName = (r.alias && r.alias !== r.voice_id) ? r.alias : r.voice_id;
      const text = `${displayName} (${r.status} / 剩余${r.remaining_uses} / 到期${r.expires_at})`;
      const opt2 = document.createElement('option');
      opt2.value = r.voice_id;
      opt2.textContent = text;
      cloneSel.appendChild(opt2);
    });
  } catch (e) {
    console.warn('load clone resources failed:', e);
  }
}

loadCloneResources();

async function refreshSelectedVoiceStatus() {
  try {
    const ttsSel = document.getElementById('voiceCloneSelect');
    const spk = ttsSel && ttsSel.value && ttsSel.value.trim();
    if (!spk) return;
    await fetch('/api/voiceclone/status', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ speaker_id: spk })
    });
    await loadCloneResources(currentMe);
  } catch {}
}

function applyVoiceSource() {
  const src = document.getElementById('voiceSource').value;
  const presetWrap = document.getElementById('voicePresetWrap');
  const cloneWrap = document.getElementById('voiceCloneWrap');
  if (src === 'clone') {
    presetWrap.style.display='none';
    cloneWrap.style.display='block';
  } else {
    presetWrap.style.display='block';
    cloneWrap.style.display='none';
  }
}

document.getElementById('voiceSource').addEventListener('change', () => {
  applyVoiceSource();
  const src = document.getElementById('voiceSource').value;
  if (src === 'clone') { refreshSelectedVoiceStatus(); }
});

// 初始应用一次，确保显示状态正确
applyVoiceSource();

async function uploadClone() {
  const spk = document.getElementById('cloneResourceSelect').value.trim();
  const lang = document.getElementById('cloneLang').value;
  const file = document.getElementById('cloneFile').files[0];
  if (!spk || !file) { alert('请填写 Speaker ID 并选择音频文件'); return; }
  const fd = new FormData();
  fd.append('speaker_id', spk);
  fd.append('language', lang);
  fd.append('file', file);
  const btn = document.getElementById('btnUpload');
  btn.disabled = true; btn.textContent = '提交中…';
  try {
    const res = await fetch('/api/voiceclone/upload', { method: 'POST', body: fd });
    const status = res.status + ' ' + res.headers.get('X-Upstream-Status');
    const rid = res.headers.get('X-Used-Resource-Id');
    const text = await res.text();
    document.getElementById('cloneOutput').textContent = `status=${status}\nrid=${rid}\n${text}`;
    try { await loadCloneResources(currentMe); } catch {}
  } catch (e) {
    alert('提交失败: ' + e.message);
  } finally {
    btn.disabled = false; btn.textContent = '提交训练 (ICL2.0)';
  }
}

async function queryClone() {
  let spk = (document.getElementById('cloneResourceSelect').value || '').trim();
  if (!spk) {
    const ttsSel = document.getElementById('voiceCloneSelect');
    spk = (ttsSel && ttsSel.value && ttsSel.value.trim()) || '';
  }
  if (!spk) { alert('请填写 Speaker ID'); return; }
  const btn = document.getElementById('btnStatus');
  btn.disabled = true; btn.textContent = '查询中…';
  try {
    const res = await fetch('/api/voiceclone/status', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ speaker_id: spk })
    });
    const status = res.status + ' ' + res.headers.get('X-Upstream-Status');
    const rid = res.headers.get('X-Used-Resource-Id');
    const text = await res.text();
    document.getElementById('cloneOutput').textContent = `status=${status}\nrid=${rid}\n${text}`;
    try { await loadCloneResources(currentMe); } catch {}
  } catch (e) {
    alert('查询失败: ' + e.message);
  } finally {
    btn.disabled = false; btn.textContent = '查询训练状态';
  }
}

on('btnUpload','click', uploadClone);
on('btnStatus','click', queryClone);

const ttsSelEl = document.getElementById('voiceCloneSelect');
if (ttsSelEl) ttsSelEl.addEventListener('change', refreshSelectedVoiceStatus);

document.getElementById('btnSaveAlias').addEventListener('click', async () => {
  const id = document.getElementById('cloneResourceSelect').value.trim();
  const alias = document.getElementById('cloneAlias').value.trim();
  if (!id || !alias) { alert('请先选择资源并填写别名'); return; }
  try {
    const res = await fetch('/api/speaker_alias', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ voice_id: id, alias })
    });
    if (!res.ok) throw new Error(await res.text());
    await loadCloneResources();
    alert('已保存');
  } catch (e) { alert('保存失败: ' + e.message); }
});
// ---- Auth ----
async function refreshMe() {
  let authed = false;
  try {
    const res = await fetch('/api/me');
    if (!res.ok) throw new Error('unauth');
    const me = await res.json();
    currentMe = me;
    authed = true;
    const ap = document.getElementById('authPane'); if (ap) ap.style.display = 'none';
    const ao = document.getElementById('authOverlay'); if (ao) ao.style.display = 'none';
    const appRoot = document.getElementById('appRoot'); if (appRoot) appRoot.style.display = 'block';
    const setText = (id, txt) => { const el = document.getElementById(id); if (el) el.textContent = txt; };
    setText('userEmail', `已登录：${me.nickname || me.email}`);
    const payBtn = document.getElementById('btnPay'); if (payBtn) payBtn.style.display = '';
    const planSel = document.getElementById('planSelect');
    if (planSel) {
      const monthlyOpt = Array.from(planSel.options).find(o=>o.value==='monthly');
      if (monthlyOpt) monthlyOpt.disabled = !!me.paid;
      planSel.value = me.paid ? 'topup' : 'monthly';
      const amt = document.getElementById('topupAmount'); if (amt) amt.style.display = planSel.value === 'topup' ? '' : 'none';
    }
    const rn = document.getElementById('renewNotice');
    if (rn) {
      const daysLeft = me.paid_until ? Math.floor((me.paid_until - Math.floor(Date.now()/1000)) / 86400) : -1;
      const show = !!me.renew_notice && !me.auto_renew && daysLeft >= 0;
      rn.style.display = show ? '' : 'none';
      rn.textContent = show ? `会员剩余约 ${Math.max(0, daysLeft)} 天，建议续费或充值` : '';
    }
    const bal = (me.balance_cents || 0) / 100; setText('userBalance', `余额：${bal.toFixed(2)}元`);
    try { await loadVoices(); } catch (e) { console.warn('loadVoices failed', e); }
    try { await loadCloneResources(me); } catch (e) { console.warn('loadCloneResources failed', e); }
    try { await loadLocalLib(); } catch (e) { console.warn('loadLocalLib failed', e); }
    try {
      if (me && me.paid && me.clone_voice_id) {
        await fetch('/api/voiceclone/status', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ speaker_id: me.clone_voice_id }) });
        await loadCloneResources(me);
      }
    } catch {}
    const greet = document.getElementById('heroGreet'); if (greet) greet.textContent = `${getGreeting()}，${me.nickname || me.email}`;
    const sub = document.getElementById('heroSubtitle'); if (sub) sub.textContent = cloneReady ? '听爸爸妈妈给你讲故事' : '两分钟录音，生成爸爸声';
    const heroBtn = document.getElementById('btnHeroStart'); if (heroBtn) { heroBtn.disabled = false; heroBtn.textContent = cloneReady ? '开始制作' : '开始采集'; }
    const cancelSub = document.getElementById('btnCancelSub'); if (cancelSub) cancelSub.style.display = me.auto_renew ? '' : 'none';
    const srcSel = document.getElementById('voiceSource');
    if (srcSel) {
      const cloneOpt = Array.from(srcSel.options).find(o=>o.value==='clone');
      if (cloneOpt) {
        const canClone = !!me.paid && !!me.clone_voice_id;
        cloneOpt.disabled = !canClone;
        if (!canClone) { srcSel.value = 'preset'; }
        else {
          const ttsSel = document.getElementById('voiceCloneSelect');
          if (ttsSel) { Array.from(ttsSel.options).forEach(o=>{ if (o.value !== me.clone_voice_id) o.remove(); }); }
        }
      }
      applyVoiceSource();
    }
    switchView('home');
    console.log('refreshMe ok', me);
  } catch (e) {
    if (!authed) {
      const ap = document.getElementById('authPane'); if (ap) ap.style.display = 'block';
      const ao = document.getElementById('authOverlay'); if (ao) ao.style.display = 'block';
      const ar = document.getElementById('appRoot'); if (ar) ar.style.display = 'block';
      const sub = document.getElementById('heroSubtitle'); if (sub) sub.textContent = '两分钟录音，生成爸爸声';
      const greet = document.getElementById('heroGreet'); if (greet) greet.textContent = getGreeting();
      const heroBtn = document.getElementById('btnHeroStart'); if (heroBtn) { heroBtn.disabled = false; heroBtn.textContent = '开始采集'; }
    } else {
      console.warn('refreshMe partial failure', e);
    }
  }
}

// 初始化本地作品列表
window.addEventListener('DOMContentLoaded', ()=>{ try { loadLocalLib(); } catch {} });

async function login() {
  const email = document.getElementById('authEmail').value.trim();
  const password = document.getElementById('authPassword').value.trim();
  const msg = document.getElementById('authMsg');
  msg.textContent = '';
  const wrap = document.getElementById('nickWrap'); if (wrap) wrap.style.display = 'none';
  const nn = document.getElementById('authNickname'); if (nn) nn.value = '';
  try {
    const res = await fetch('/api/login', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({email, password}) });
    if (!res.ok) throw new Error(await res.text());
    const ap = document.getElementById('authPane'); if (ap) ap.style.display = 'none';
    const ao = document.getElementById('authOverlay'); if (ao) ao.style.display = 'none';
    const ar = document.getElementById('appRoot'); if (ar) ar.style.display = 'block';
    switchView('home');
    await refreshMe();
  } catch (e) { msg.textContent = e.message; }
}

async function register() {
  const email = document.getElementById('authEmail').value.trim();
  const nickname = document.getElementById('authNickname').value.trim();
  const password = document.getElementById('authPassword').value.trim();
  const msg = document.getElementById('authMsg');
  msg.textContent = '';
  try {
    const wrap = document.getElementById('nickWrap');
    if (wrap && wrap.style.display === 'none') { wrap.style.display = ''; msg.textContent = '请填写昵称后再点击注册'; return; }
    if (!nickname) { msg.textContent = '昵称不能为空'; return; }
    if (!/^([A-Za-z0-9\u4e00-\u9fa5]{2,20})$/.test(nickname)) { msg.textContent = '昵称需为2-20位中英文或数字'; return; }
    const res = await fetch('/api/register', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({email, password, nickname}) });
    if (!res.ok) throw new Error(await res.text());
    const ap = document.getElementById('authPane'); if (ap) ap.style.display = 'none';
    const ao = document.getElementById('authOverlay'); if (ao) ao.style.display = 'none';
    const ar = document.getElementById('appRoot'); if (ar) ar.style.display = 'block';
    switchView('home');
    await refreshMe();
  } catch (e) { msg.textContent = e.message; }
}

async function pay() {
  const msg = document.getElementById('authMsg');
  msg.textContent = '';
  try {
    const plan = document.getElementById('planSelect').value;
    const amtEl = document.getElementById('topupAmount');
    let amountCents = 0;
    if (plan === 'topup') {
      const val = parseFloat(amtEl.value || '0');
      if (!val || val <= 0) { alert('请输入充值金额'); return; }
      amountCents = Math.round(val * 100);
    }
    const res = await fetch('/api/orders/create', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ plan, amount: amountCents }) });
    if (!res.ok) throw new Error(await res.text());
    const data = await res.json();
    const orderId = data.order_id || data.out_trade_no || '';
    const codeUrl = data.code_url || '';
    if (codeUrl) {
      msg.innerHTML = `请使用微信扫码完成支付：<br><a href="${codeUrl}" target="_blank">${codeUrl}</a>`;
    }
    if (orderId) {
      let tries = 0;
      const tick = setInterval(async () => {
        try {
          const s = await fetch(`/api/orders/status?order_id=${encodeURIComponent(orderId)}`);
          if (!s.ok) throw new Error(await s.text());
          const j = await s.json();
          if (j.status === 'paid') {
            clearInterval(tick);
            await refreshMe();
            msg.textContent = '';
          }
        } catch {}
        tries++;
        if (tries > 90) { clearInterval(tick); }
      }, 2000);
    }
  } catch (e) { msg.textContent = e.message; }
}

async function logout() {
  try {
    const res = await fetch('/api/logout', { method:'POST' });
    if (!res.ok) throw new Error(await res.text());
  } catch {}
  await refreshMe();
}

on('btnLogin','click', login);
on('btnRegister','click', register);
on('btnPay','click', pay);
on('btnLogout','click', logout);
on('btnLogoutIcon','click', logout);
on('btnLogoutHero','click', logout);
on('btnCancelSub','click', async ()=>{ try { const res = await fetch('/api/subscription/cancel', { method:'POST' }); if (!res.ok) throw new Error(await res.text()); await refreshMe(); } catch (e) { alert('取消失败: ' + e.message); } });

const userEmailEl = document.getElementById('userEmail');
if (userEmailEl) userEmailEl.addEventListener('click', ()=>{
  const e = document.getElementById('profileEmail'); if (e) e.textContent = (currentMe && currentMe.email) || '';
  const b = document.getElementById('profileBalance'); if (b) { const bal = (currentMe && currentMe.balance_cents || 0)/100; b.textContent = bal.toFixed(2)+'元'; }
  const pu = document.getElementById('profilePaidUntil'); if (pu) { const ts = (currentMe && currentMe.paid_until) || 0; pu.textContent = ts>0 ? new Date(ts*1000).toLocaleDateString() : '未开通'; }
  const vq = document.getElementById('profileVipQuota'); if (vq) vq.textContent = (currentMe && currentMe.vip_quota_left || 0);
  const ar = document.getElementById('profileAutoRenew'); if (ar) ar.textContent = (currentMe && currentMe.auto_renew) ? '已开启' : '未开启';
  const n = document.getElementById('profileNickname'); if (n) n.value = (currentMe && (currentMe.nickname || ''));
  switchView('profile');
});
const heroGreetEl = document.getElementById('heroGreet');
if (heroGreetEl) heroGreetEl.addEventListener('click', ()=>{
  const e = document.getElementById('profileEmail'); if (e) e.textContent = (currentMe && currentMe.email) || '';
  const b = document.getElementById('profileBalance'); if (b) { const bal = (currentMe && currentMe.balance_cents || 0)/100; b.textContent = bal.toFixed(2)+'元'; }
  const pu = document.getElementById('profilePaidUntil'); if (pu) { const ts = (currentMe && currentMe.paid_until) || 0; pu.textContent = ts>0 ? new Date(ts*1000).toLocaleDateString() : '未开通'; }
  const vq = document.getElementById('profileVipQuota'); if (vq) vq.textContent = (currentMe && currentMe.vip_quota_left || 0);
  const ar = document.getElementById('profileAutoRenew'); if (ar) ar.textContent = (currentMe && currentMe.auto_renew) ? '已开启' : '未开启';
  const n = document.getElementById('profileNickname'); if (n) n.value = (currentMe && (currentMe.nickname || ''));
  switchView('profile');
});
const btnProfileSave = document.getElementById('btnProfileSave');
if (btnProfileSave) btnProfileSave.addEventListener('click', async ()=>{
  try {
    const v = document.getElementById('profileNickname').value.trim();
    if (!/^([A-Za-z0-9\u4e00-\u9fa5]{2,20})$/.test(v)) { alert('昵称需为2-20位中英文或数字'); return; }
    const res = await fetch('/api/profile/nickname', { method:'POST', headers:{'Content-Type':'application/json'}, body: JSON.stringify({ nickname: v }) });
    if (!res.ok) throw new Error(await res.text());
    switchView('home');
    await refreshMe();
  } catch (e) { alert('保存失败: ' + e.message); }
});
const btnProfileCancel = document.getElementById('btnProfileCancel');
if (btnProfileCancel) btnProfileCancel.addEventListener('click', ()=> switchView('home'));

refreshMe();

const planSelEl = document.getElementById('planSelect');
if (planSelEl) planSelEl.addEventListener('change', () => {
  const v = document.getElementById('planSelect').value;
  const amt = document.getElementById('topupAmount');
  if (amt) amt.style.display = v === 'topup' ? '' : 'none';
});

let mediaStream = null;
let recTick = null;
let recStartTs = 0;
let audioCtx = null;
let sourceNode = null;
let scriptNode = null;
let pcmFloat = [];
let sourceRate = 48000;
let currentMe = null;
let cloneReady = false;
let lastAudioBlob = null;
let lastAudioMeta = null;
let localItems = [];
let localIndex = 0;

function getGreeting() {
  const h = new Date().getHours();
  if (h >= 6 && h < 10) return '早上好';
  if (h >= 10 && h < 12) return '上午好';
  if (h >= 12 && h < 14) return '中午好';
  if (h >= 14 && h < 18) return '下午好';
  return '晚上好';
}

async function blobToWavPCM(blob, targetSampleRate=16000) {
  const ab = await blob.arrayBuffer();
  const AC = window.AudioContext || window.webkitAudioContext;
  const ctx = new AC();
  const decoded = await ctx.decodeAudioData(ab);
  const ch0 = decoded.numberOfChannels > 0 ? decoded.getChannelData(0) : new Float32Array(0);
  const ch1 = decoded.numberOfChannels > 1 ? decoded.getChannelData(1) : null;
  const srcRate = decoded.sampleRate;
  const len = ch0.length;
  const outLen = Math.floor(len * targetSampleRate / srcRate);
  const mono = new Float32Array(outLen);
  for (let i=0;i<outLen;i++) {
    const t = i * srcRate / targetSampleRate;
    const i0 = Math.floor(t);
    const i1 = Math.min(i0+1, len-1);
    const frac = t - i0;
    const s0 = ch0[i0] + (ch1 ? ch1[i0] : 0);
    const s1 = ch0[i1] + (ch1 ? ch1[i1] : 0);
    mono[i] = (s0 + (s1 - s0) * frac) * (ch1 ? 0.5 : 1.0);
  }
  const bytesPerSample = 2;
  const blockAlign = 1 * bytesPerSample;
  const byteRate = targetSampleRate * blockAlign;
  const dataSize = mono.length * bytesPerSample;
  const buffer = new ArrayBuffer(44 + dataSize);
  const view = new DataView(buffer);
  function writeString(offset, s){ for(let i=0;i<s.length;i++){ view.setUint8(offset+i, s.charCodeAt(i)); } }
  writeString(0, 'RIFF');
  view.setUint32(4, 36 + dataSize, true);
  writeString(8, 'WAVE');
  writeString(12, 'fmt ');
  view.setUint32(16, 16, true); // PCM chunk size
  view.setUint16(20, 1, true);  // PCM format
  view.setUint16(22, 1, true);  // channels
  view.setUint32(24, targetSampleRate, true);
  view.setUint32(28, byteRate, true);
  view.setUint16(32, blockAlign, true);
  view.setUint16(34, 8 * bytesPerSample, true); // bits per sample
  writeString(36, 'data');
  view.setUint32(40, dataSize, true);
  let offset = 44;
  for (let i=0;i<mono.length;i++){
    let s = Math.max(-1, Math.min(1, mono[i]));
    view.setInt16(offset, s < 0 ? s * 0x8000 : s * 0x7FFF, true);
    offset += 2;
  }
  try { ctx.close(); } catch {}
  return new Blob([buffer], { type: 'audio/wav' });
}

async function floatsToPCM16Wav(floatData, srcRate, targetRate=16000) {
  const len = floatData.length;
  const outLen = Math.floor(len * targetRate / srcRate);
  const mono = new Float32Array(outLen);
  for (let i=0;i<outLen;i++) {
    const t = i * srcRate / targetRate;
    const i0 = Math.floor(t);
    const i1 = Math.min(i0+1, len-1);
    const frac = t - i0;
    const s0 = floatData[i0];
    const s1 = floatData[i1];
    mono[i] = s0 + (s1 - s0) * frac;
  }
  const bytesPerSample = 2;
  const blockAlign = bytesPerSample;
  const byteRate = targetRate * blockAlign;
  const dataSize = mono.length * bytesPerSample;
  const buffer = new ArrayBuffer(44 + dataSize);
  const view = new DataView(buffer);
  function writeString(offset, s){ for(let i=0;i<s.length;i++){ view.setUint8(offset+i, s.charCodeAt(i)); } }
  writeString(0, 'RIFF');
  view.setUint32(4, 36 + dataSize, true);
  writeString(8, 'WAVE');
  writeString(12, 'fmt ');
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, targetRate, true);
  view.setUint32(28, byteRate, true);
  view.setUint16(32, blockAlign, true);
  view.setUint16(34, 8 * bytesPerSample, true);
  writeString(36, 'data');
  view.setUint32(40, dataSize, true);
  let offset = 44;
  for (let i=0;i<mono.length;i++){
    let s = Math.max(-1, Math.min(1, mono[i]));
    view.setInt16(offset, s < 0 ? s * 0x8000 : s * 0x7FFF, true);
    offset += 2;
  }
  return new Blob([buffer], { type: 'audio/wav' });
}

async function startRec() {
  try {
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) throw new Error('不支持录音');
    const btn = document.getElementById('btnHoldRec'); if (btn) btn.textContent = '录音中…';
    mediaStream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation:true, noiseSuppression:true } });
    const AC = window.AudioContext || window.webkitAudioContext;
    audioCtx = new AC();
    sourceRate = audioCtx.sampleRate || 48000;
    sourceNode = audioCtx.createMediaStreamSource(mediaStream);
    scriptNode = audioCtx.createScriptProcessor(4096, 1, 1);
    pcmFloat = [];
    scriptNode.onaudioprocess = (e) => {
      const ch = e.inputBuffer.getChannelData(0);
      pcmFloat.push(new Float32Array(ch));
    };
    sourceNode.connect(scriptNode);
    scriptNode.connect(audioCtx.destination);
    const timerEl = document.getElementById('recTimer');
    recStartTs = Date.now();
    if (timerEl) timerEl.textContent = '00:00';
    recTick = setInterval(() => {
      const s = Math.floor((Date.now() - recStartTs) / 1000);
      const mm = String(Math.floor(s / 60)).padStart(2, '0');
      const ss = String(s % 60).padStart(2, '0');
      if (timerEl) timerEl.textContent = `${mm}:${ss}`;
      if (s >= 120) stopRecUpload();
    }, 500);
  } catch (e) {
    alert('无法开始录音: ' + e.message);
  }
}

async function stopRecUpload() {
  try {
    const hold = document.getElementById('btnHoldRec'); if (hold) hold.textContent = '按住录音';
    if (recTick) { clearInterval(recTick); recTick = null; }
    try { scriptNode && scriptNode.disconnect(); } catch {}
    try { sourceNode && sourceNode.disconnect(); } catch {}
    try { audioCtx && audioCtx.close(); } catch {}
    try { mediaStream && mediaStream.getTracks().forEach(t=>t.stop()); } catch {}
    let total = 0; for (const f of pcmFloat) total += f.length;
    if (total < sourceRate) { pcmFloat = []; alert('录音过短，请按住至少1秒'); return; }
    const merged = new Float32Array(total);
    let off = 0; for (const f of pcmFloat) { merged.set(f, off); off += f.length; }
    const wavBlob = await floatsToPCM16Wav(merged, sourceRate, 16000);
    const file = new File([wavBlob], `recording.wav`, { type: 'audio/wav' });
    const fd = new FormData();
    const selEl = document.getElementById('cloneResourceSelect');
    const spk = (selEl && selEl.value && selEl.value.trim()) || (currentMe && currentMe.clone_voice_id) || '';
    const lang = document.getElementById('cloneLang').value;
    if (!spk) { alert('请先选择或分配复刻资源'); return; }
    fd.append('speaker_id', spk);
    fd.append('language', lang);
    fd.append('file', file);
    const btnStart = document.getElementById('btnStartRec'); if (btnStart) btnStart.disabled = true;
    const out = document.getElementById('cloneOutput');
    out.textContent = '正在上传录音…';
    const res = await fetch('/api/voiceclone/upload', { method: 'POST', body: fd });
    const status = res.status + ' ' + res.headers.get('X-Upstream-Status');
    const rid = res.headers.get('X-Used-Resource-Id');
    const text = await res.text();
    out.textContent = `status=${status}\nrid=${rid}\n${text}`;
    try { await loadCloneResources(currentMe); } catch {}
  } catch (e) {
    alert('上传失败: ' + e.message);
  } finally {
    mediaStream = null; audioCtx = null; sourceNode = null; scriptNode = null; pcmFloat = [];
    const sBtn = document.getElementById('btnStartRec'); if (sBtn) sBtn.disabled = false;
  }
}

on('btnStartRec','click', startRec);
on('btnStopRec','click', stopRecUpload);

function switchView(key) {
  const views = ['home','capture','editor','player','profile'];
  views.forEach(v=>{
    const el = document.getElementById('view-'+v);
    if (el) el.classList.toggle('active', v===key);
  });
  const nav = document.querySelectorAll('#bottomNav button');
  nav.forEach(b=>b.classList.toggle('active', b.getAttribute('data-nav')===key));
}

document.querySelectorAll('#bottomNav button, .btn-primary[data-nav]').forEach(btn=>{
  btn.addEventListener('click', ()=>{
    const key = btn.getAttribute('data-nav');
    switchView(key);
  });
});

const heroBtn = document.getElementById('btnHeroStart');
if (heroBtn) heroBtn.addEventListener('click', ()=>{
  if (cloneReady) switchView('editor'); else switchView('capture');
});

const holdBtn = document.getElementById('btnHoldRec');
if (holdBtn) {
  holdBtn.addEventListener('pointerdown', (e)=>{ e.preventDefault(); startRec(); });
  ['pointerup','pointercancel','pointerleave'].forEach(ev=> holdBtn.addEventListener(ev, (e)=>{ e.preventDefault(); stopRecUpload(); }));
}

const backBtn = document.getElementById('btnBackToEditor');
if (backBtn) backBtn.addEventListener('click', ()=> switchView('editor'));

document.querySelectorAll('.chip').forEach(c=>{
  c.addEventListener('click', ()=>{
    const t = document.getElementById('text');
    t.value = c.getAttribute('data-fill');
    document.getElementById('charCount').textContent = t.value.length;
  });
});

async function magic() {
  const txt = document.getElementById('text').value.trim();
  if (!txt) { alert('请输入文本或选择快捷话题'); return; }
  if (txt.length > 1200) { await generateBatch('btnMagic'); }
  else { await generate('btnMagic'); }
  switchView('player');
}

on('btnMagic','click', magic);

// IndexedDB 本地库
let dbPromise = null;
function openDB() {
  if (dbPromise) return dbPromise;
  dbPromise = new Promise((resolve, reject)=>{
    const req = indexedDB.open('audioLib', 1);
    req.onupgradeneeded = (e)=>{
      const db = e.target.result;
      if (!db.objectStoreNames.contains('items')) {
        const os = db.createObjectStore('items', { keyPath: 'id' });
        os.createIndex('createdAt', 'createdAt');
      }
    };
    req.onsuccess = ()=> resolve(req.result);
    req.onerror = ()=> reject(req.error);
  });
  return dbPromise;
}

async function saveLocal() {
  if (!lastAudioBlob) { alert('没有可保存的音频'); return; }
  const db = await openDB();
  const id = Date.now().toString(36) + Math.random().toString(36).slice(2,8);
  const title = (lastAudioMeta && lastAudioMeta.text ? lastAudioMeta.text.slice(0,18) : (lastAudioMeta && lastAudioMeta.label) || '音频');
  const tx = db.transaction('items','readwrite');
  await new Promise((resolve, reject)=>{
    const put = tx.objectStore('items').put({ id, createdAt: Date.now(), title, note: '', meta: lastAudioMeta, blob: lastAudioBlob });
    put.onsuccess = ()=> resolve();
    put.onerror = ()=> reject(put.error);
  });
  await loadLocalLib();
  alert('已保存到本地');
}

async function loadLocalLib() {
  const db = await openDB();
  const out = document.getElementById('localLib'); if (!out) return;
  const tx = db.transaction('items','readonly');
  const os = tx.objectStore('items');
  const req = os.getAll();
  const items = await new Promise((resolve, reject)=>{ req.onsuccess = ()=> resolve(req.result||[]); req.onerror = ()=> reject(req.error); });
  items.sort((a,b)=>b.createdAt-a.createdAt);
  localItems = items;
  if (localIndex >= localItems.length) localIndex = 0;
  renderLocalCard();
}

function renderLocalCard() {
  const out = document.getElementById('localLib'); if (!out) return;
  out.innerHTML = '';
  const cntEl = document.getElementById('localCount'); if (cntEl) cntEl.textContent = String(localItems?.length || 0);
  if (!localItems || localItems.length === 0) { out.innerHTML = '<div class="log">暂无本地作品</div>'; return; }
  const it = localItems[localIndex];
  const meta = it.meta||{};
  const title = it.title || (meta.text||'').slice(0,18) || (meta.label||'音频');
  const note = it.note || '';
  const div = document.createElement('div'); div.className='card';
  div.innerHTML = `<div><div class=\"title\">${title}${(meta.text||'').length>18?'…':''}</div><div class=\"pill\">${meta.label||''} · ${meta.speed||''}${note?(' · '+note):''}</div></div><div style=\"display:flex; gap:8px\"><button class=\"btn-icon\" data-play=\"${it.id}\">▶</button><button class=\"btn-icon\" data-edit=\"${it.id}\">✎</button><button class=\"btn-icon\" data-del=\"${it.id}\">🗑</button></div>`;
  out.appendChild(div);
}

async function playLocal(id) {
  const db = await openDB();
  const tx = db.transaction('items','readonly');
  const os = tx.objectStore('items');
  const it = await new Promise((resolve,reject)=>{ const q=os.get(id); q.onsuccess=()=>resolve(q.result); q.onerror=()=>reject(q.error); });
  if (!it) return;
  const url = URL.createObjectURL(it.blob);
  const audio = document.getElementById('audio'); audio.src=url; audio.play();
  const m = it.meta||{};
  const pv = document.getElementById('playerVoice'); if (pv) pv.textContent = m.label||'音色';
  const ps = document.getElementById('playerSpeed'); if (ps) ps.textContent = '语速 ' + (m.speed||'');
  const pc = document.getElementById('playerChars'); if (pc) pc.textContent = '字数 ' + (m.chars||'');
  const pk = document.getElementById('playerCost'); if (pk) pk.textContent = '费用 ' + ((m.cost||0)/100).toFixed(2) + '元';
  const pt = document.getElementById('playerText'); if (pt) pt.value = m.text||'';
  const dl = document.getElementById('btnDownloadAudio'); if (dl) { dl.href = url; }
  switchView('player');
}

async function deleteLocal(id) {
  const db = await openDB();
  const tx = db.transaction('items','readwrite');
  await new Promise((resolve,reject)=>{ const d = tx.objectStore('items').delete(id); d.onsuccess=()=>resolve(); d.onerror=()=>reject(d.error); });
  await loadLocalLib();
}

on('btnSaveLocal','click', saveLocal);

const localLibEl = document.getElementById('localLib');
if (localLibEl) localLibEl.addEventListener('click', async (e)=>{
  const p = e.target.closest('button[data-play]');
  const d = e.target.closest('button[data-del]');
  const ed = e.target.closest('button[data-edit]');
  if (p) { await playLocal(p.getAttribute('data-play')); }
  else if (ed) {
    const id = ed.getAttribute('data-edit');
    const db = await openDB();
    const tx = db.transaction('items','readwrite');
    const os = tx.objectStore('items');
    const it = await new Promise((resolve,reject)=>{ const q=os.get(id); q.onsuccess=()=>resolve(q.result); q.onerror=()=>reject(q.error); });
    if (!it) return;
    const newTitle = prompt('作品名称', it.title || ''); if (newTitle === null) return;
    const newNote = prompt('备注', it.note || '');
    it.title = (newTitle||'').trim(); it.note = (newNote||'').trim();
    await new Promise((resolve,reject)=>{ const put=os.put(it); put.onsuccess=()=>resolve(); put.onerror=()=>reject(put.error); });
    await loadLocalLib();
  }
  else if (d) { await deleteLocal(d.getAttribute('data-del')); }
});

function nextLocal() {
  if (!localItems.length) return;
  localIndex = (localIndex + 1) % localItems.length;
  renderLocalCard();
}
function prevLocal() {
  if (!localItems.length) return;
  localIndex = (localIndex - 1 + localItems.length) % localItems.length;
  renderLocalCard();
}
on('btnLocalNext','click', nextLocal);
on('btnLocalPrev','click', prevLocal);

// 简单滑动切换
let touchX = null;
if (localLibEl) {
  localLibEl.addEventListener('touchstart', (e)=>{ touchX = e.touches[0].clientX; });
  localLibEl.addEventListener('touchend', (e)=>{ if (touchX==null) return; const dx = e.changedTouches[0].clientX - touchX; touchX=null; if (dx>30) prevLocal(); else if (dx<-30) nextLocal(); });
}


const storyListEl = document.getElementById('storyList');
if (storyListEl) storyListEl.addEventListener('click', async (e) => {
  const btn = e.target.closest('button[data-story]');
  if (!btn) return;
  const t = document.getElementById('text');
  t.value = btn.getAttribute('data-story');
  document.getElementById('charCount').textContent = t.value.length;
  await magic();
});

// 快捷话题：从服务器随机加载示例文本
document.querySelectorAll('.chip[data-type]').forEach(chip => {
  chip.addEventListener('click', async ()=>{
    const type = chip.getAttribute('data-type');
    try {
      const res = await fetch('/api/samples?type=' + encodeURIComponent(type));
      if (!res.ok) throw new Error(await res.text());
      const data = await res.json();
      const t = document.getElementById('text');
      t.value = data.text || '';
      document.getElementById('charCount').textContent = t.value.length;
    } catch (e) {
      alert('加载示例失败: ' + e.message);
    }
  });
});

document.getElementById('textFile').addEventListener('change', async (e) => {
  try {
    const f = e.target.files[0];
    if (!f) return;
    const buf = await f.text();
    const t = document.getElementById('text');
    t.value = buf;
    document.getElementById('charCount').textContent = t.value.length;
  } catch {}
});

async function generateBatch(triggerId) {
  const btn = document.getElementById(triggerId || 'generateBatch') || document.getElementById('btnMagic');
  if (btn) { btn.disabled = true; btn.textContent = '生成中…'; }
  const src = document.getElementById('voiceSource').value;
  const select = src === 'clone' ? document.getElementById('voiceCloneSelect') : document.getElementById('voiceSelect');
  const voice = select.value.trim();
  const payload = {
    text: document.getElementById('text').value,
    voice_type: voice,
    speed: parseFloat(document.getElementById('speed').value),
    encoding: 'wav',
    segment_chars: 800
  };
  try {
    const res = await fetch('/api/tts_batch', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload)
    });
    if (!res.ok) throw new Error(await res.text());
    const chars = parseInt(res.headers.get('X-Chars') || '0', 10);
    const cost = parseInt(res.headers.get('X-Cost-Cents') || '0', 10);
    const buf = await res.arrayBuffer();
    const blob = new Blob([buf], { type: 'audio/wav' });
    const url = URL.createObjectURL(blob);
    const audio = document.getElementById('audio');
    audio.src = url; audio.play();
    const select = document.getElementById('voiceSource').value === 'clone' ? document.getElementById('voiceCloneSelect') : document.getElementById('voiceSelect');
    const label = select.options[select.selectedIndex] ? (select.options[select.selectedIndex].textContent.split(' (')[0]) : '';
    const speedVal = document.getElementById('speed').value + 'x';
    const pv = document.getElementById('playerVoice'); if (pv) pv.textContent = label || '音色';
    const ps = document.getElementById('playerSpeed'); if (ps) ps.textContent = '语速 ' + speedVal;
    const pc = document.getElementById('playerChars'); if (pc) pc.textContent = '字数 ' + (chars || document.getElementById('text').value.length);
    const pk = document.getElementById('playerCost'); if (pk) pk.textContent = '费用 ' + (cost/100).toFixed(2) + '元';
    const pt = document.getElementById('playerText'); if (pt) pt.value = document.getElementById('text').value;
    const dl = document.getElementById('btnDownloadAudio'); if (dl) { dl.href = url; }
    lastAudioBlob = blob;
    lastAudioMeta = { label, speed: speedVal, chars, cost, text: document.getElementById('text').value };
  } catch (e) {
    alert('生成失败: ' + e.message);
  } finally {
    if (btn) { btn.disabled = false; btn.textContent = btn.id === 'btnMagic' ? '施展魔法（生成音频）' : '批量生成长文音频'; }
  }
}

on('generateBatch','click', generateBatch);
