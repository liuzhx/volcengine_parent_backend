<template>
  <view class="view">
    <view class="hero">
      <view style="display:flex; justify-content:space-between; align-items:center">
        <view class="greet">{{ greetText }}</view>
        <button class="btn-icon" @click="logout">退出</button>
      </view>
      <view class="card-list" style="margin-top:12px">
        <view class="card">
          <view>
            <view class="title">新建故事</view>
            <view class="pill">听爸爸妈妈给你讲故事</view>
          </view>
          <button class="btn-primary" @click="goEditor">开始制作</button>
        </view>
      </view>
    </view>
    <view class="panel">
      <view class="cover">正在播放</view>
      <view class="player" style="margin-top:16px">
        <audio ref="audioEl" :src="src" controls style="width:100%"></audio>
        <view style="margin-top:12px; display:flex; flex-wrap:wrap; gap:8px">
          <text class="pill">{{ voiceName }}</text>
          <text class="pill">语速 {{ Number(speed).toFixed(1) }}x</text>
          <text class="pill">字数 {{ chars }}</text>
          <text class="pill">费用 {{ (Number(cost)||0)/100 }}元</text>
        </view>
        <view class="editor" style="margin-top:12px">
          <textarea :value="text" rows="6" readonly></textarea>
        </view>
        <view class="actions" style="margin-top:8px">
          <button class="btn-secondary" @click="back">返回制作</button>
          <button class="btn-primary" @click="downloadAudio">下载音频</button>
          <button class="btn-primary" @click="saveLocal">保存到本地</button>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, onMounted, onUnmounted, watch, computed } from 'vue'
const src = ref('')
const text = ref('')
const chars = ref('0')
const cost = ref('0')
const voice = ref('')
const speed = ref('1.0')
const audioEl = ref(null)
const me = ref({})
const voiceName = ref('默认')

function back() { uni.navigateBack() }
function goEditor() { uni.navigateTo({ url:'/pages/editor/index' }) }
function req(url, method, data, respType) {
  return new Promise((resolve,reject)=>{
    uni.request({ url, method, data, header:{'Content-Type':'application/json'}, responseType: respType||'text', withCredentials: true, success: resolve, fail: reject })
  })
}
const greetText = computed(()=>{
  const n = me.value.nickname || '爸爸'
  const hour = new Date().getHours()
  const hi = hour>=6 && hour<12 ? '早上好' : hour<18 ? '下午好' : '晚上好'
  return hi + '，' + n
})
async function refreshMe() {
  try { const r = await req('/api/me','GET'); if (r.statusCode>=200 && r.statusCode<300) { me.value = r.data||{} } } catch {}
}
async function resolveVoiceName(vt) {
  try {
    const r = await req('/api/voices','GET')
    if (r.statusCode>=200 && r.statusCode<300) {
      const list = r.data.voices||[]
      const f = list.find(x=> x.voice_type===vt)
      if (f && f.name) { voiceName.value = f.name; return }
    }
  } catch {}
  try {
    const a = await req('/api/speaker_alias','GET')
    if (a.statusCode>=200 && a.statusCode<300) {
      const aliases = a.data.aliases||[]
      const f = aliases.find(x=> x.voice_id===vt)
      if (f && f.alias) { voiceName.value = f.alias; return }
    }
  } catch {}
  voiceName.value = vt || '默认'
}

onMounted(()=>{
  try {
    const pages = getCurrentPages()
    const cur = pages[pages.length-1]
    const q = (cur && cur.options) || {}
    src.value = decodeURIComponent(q.src||'')
    text.value = decodeURIComponent(q.text||'')
    chars.value = q.chars||'0'
    cost.value = q.cost||'0'
    voice.value = decodeURIComponent(q.voice||'')
    speed.value = q.speed||'1.0'
    if (audioEl.value) {
      audioEl.value.playbackRate = Number(speed.value)||1.0
    }
    refreshMe()
    resolveVoiceName(voice.value||'')
  } catch {}
})

watch(speed, (v)=>{ try { if (audioEl.value) audioEl.value.playbackRate = Number(v)||1.0 } catch {} })

onUnmounted(()=>{ try { if (audioEl.value) audioEl.value.pause() } catch {} })

async function toDataUrl(u){ const resp = await fetch(u); const blob = await resp.blob(); return new Promise((resolve)=>{ const fr = new FileReader(); fr.onload = ()=> resolve(fr.result); fr.readAsDataURL(blob) }) }
async function saveLocal(){ try { const dataUrl = await toDataUrl(src.value); const item = { id: Date.now().toString(), name: '未命名作品', createdAt: Date.now(), text: text.value, chars, cost, voice: voice.value, speed: speed.value, dataUrl }; const s = uni.getStorageSync('localLib')||'[]'; const arr = JSON.parse(s); arr.unshift(item); uni.setStorageSync('localLib', JSON.stringify(arr)); uni.showToast({ title:'已保存' }) } catch { uni.showToast({ title:'保存失败', icon:'none' }) } }
async function downloadAudio(){ try { const a = document.createElement('a'); a.href = src.value||''; a.download = (voice.value||'audio') + '.wav'; document.body.appendChild(a); a.click(); document.body.removeChild(a); } catch { uni.showToast({ title:'下载失败', icon:'none' }) } }
async function logout(){ try { await req('/api/logout','POST',{}); uni.navigateTo({ url:'/pages/home/index' }) } catch {} }
</script>

<style scoped>
.pill { display: inline-block; }
</style>
