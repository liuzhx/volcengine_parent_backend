<template>
  <view class="container">
    <view v-if="route.path === '/pages/home/index'"><Home /></view>
    <view v-else-if="route.path === '/pages/capture/index'"><Capture /></view>
    <view v-else-if="route.path === '/pages/editor/index'"><Editor /></view>
    <view v-else-if="route.path === '/pages/player/index'"><Player /></view>
    <view v-else-if="route.path === '/pages/profile/index'"><Profile /></view>
    <view v-else><Home /></view>
    <view class="tabbar">
      <button v-for="t in tabs" :key="t.path" class="tabbtn" :class="{active: route.path===t.path}" @click="go(t.path)">{{ t.text }}</button>
    </view>
  </view>
</template>

<script setup>
import { ref, onMounted, onUnmounted } from 'vue'
import Home from './pages/home/index.vue'
import Capture from './pages/capture/index.vue'
import Editor from './pages/editor/index.vue'
import Player from './pages/player/index.vue'
import Profile from './pages/profile/index.vue'

function parseHash() {
  const h = typeof window !== 'undefined' ? (window.location.hash||'') : ''
  const s = h.startsWith('#') ? h.slice(1) : h
  const [path, qs=''] = s.split('?')
  const q = {}
  if (qs) {
    qs.split('&').forEach(p=>{
      const [k,v] = p.split('=')
      if (k) q[k] = decodeURIComponent(v||'')
    })
  }
  return { path: path||'/pages/home/index', query: q }
}
const route = ref(parseHash())
function handleHash(){ route.value = parseHash() }
onMounted(()=>{ if (typeof window!=='undefined'){ window.addEventListener('hashchange', handleHash) } })
onUnmounted(()=>{ if (typeof window!=='undefined'){ window.removeEventListener('hashchange', handleHash) } })
const tabs = [
  { path: '/pages/home/index', text: '首页' },
  { path: '/pages/capture/index', text: '采集' },
  { path: '/pages/editor/index', text: '制作' },
  { path: '/pages/player/index', text: '播放' },
]
function go(path) {
  if (typeof window==='undefined') return
  window.location.hash = path
}
</script>

<style>
:root, html, body, #app { height: 100%; }
:root { color-scheme: light; }
body { margin:0; font-family: ui-sans-serif, system-ui, -apple-system; background:#0e1420; color:#f4f4f4; -webkit-font-smoothing: antialiased; -moz-osx-font-smoothing: grayscale; overflow-x: hidden; }
* { box-sizing: border-box; }
.container { max-width: 860px; margin: 0 auto; padding: 16px; padding-bottom: 72px; }
/* 关键：自定义元素在浏览器中默认是 inline，必须强制为块级，否则布局会撕裂 */
view, picker { display: block; width: 100%; }
text { display: inline; }
.hero { background: linear-gradient(180deg, #ffb774 0%, #ffe6c5 100%); color:#2b1d10; padding:24px 16px; border-bottom-left-radius:24px; border-bottom-right-radius:24px; }
.hero .greet { font-size:20px; font-weight:600; }
.card-list { margin-top:16px; display:flex; flex-direction:column; gap:12px; }
.card { background:#fff7eb; color:#2b1d10; border-radius:16px; padding:16px; display:flex; align-items:center; justify-content:space-between; box-shadow: 0 4px 12px rgba(0,0,0,0.15); }
.card .title { font-weight:600; }
.card .title { font-weight:600; }
.pill { background:#ffd9a2; color:#5a3b22; padding:6px 10px; border-radius:999px; font-size:12px; }
.view { padding:16px; }
.panel { background:#111722; border:1px solid #2a2f3a; border-radius:16px; padding:16px; }
.form-row { display:flex; flex-wrap:wrap; gap:8px; align-items:center; }
.form-row select, .form-row input { flex:1 1 220px; min-width:0; max-width:100%; }
.form-row button { flex:0 0 auto; margin-top:8px; }
.form-row .btn-secondary { margin-left:auto; }
.inner-panel { background:#0f1521; border-color:#2a3446; }
.select-box { flex:1 1 auto; background:#0f1521; border:1px solid #2a3446; border-radius:16px; padding:10px 14px; }
.select-label { color:#cbd0d6; font-size:14px; }
.pay-box { max-width: 360px; }
label { font-size:14px; color:#aab4c5; }
select, input { background:#0f131b; color:#fff; border:1px solid #2a2f3a; border-radius:12px; padding:12px; }
.form-group { margin-top:12px; }
.form-group label { display:block; margin-bottom:6px; }
.form-group input, .form-group select { width:100%; box-sizing:border-box; }
.slider input[type=range] { width:100%; }
.editor { background:#111722; border:1px solid #2a2f3a; border-radius:16px; padding:16px; margin-top:16px; position:relative; }
.editor textarea { width:100%; background:#0f131b; color:#fff; border:1px solid #2a2f3a; border-radius:8px; padding:12px; }
.chars { position:absolute; right:20px; bottom:16px; color:#8aa0b8; font-size:12px; }
.actions { display:flex; justify-content:flex-end; gap:8px; margin-top:16px; }
.btn-primary { background:#ff9f51; color:#2b1d10; border:none; padding:12px 18px; border-radius:12px; cursor:pointer; }
.btn-secondary { background:#2563eb; color:#fff; border:none; padding:12px 18px; border-radius:12px; cursor:pointer; }
.btn-ghost { background:transparent; color:#cbd0d6; border:1px solid #2a2f3a; padding:12px 18px; border-radius:12px; cursor:pointer; }
.btn-icon { background:transparent; color:#cbd0d6; border:1px solid #2a2f3a; width:32px; height:32px; border-radius:8px; display:inline-flex; align-items:center; justify-content:center; }
.toolbar-btn { background:#1a2230; color:#cbd0d6; border:1px solid #2a2f3a; width:36px; height:36px; border-radius:10px; display:inline-flex; align-items:center; justify-content:center; }
.soft-card { background:#fff4e6; color:#1f2430; border-radius:16px; padding:12px 16px; display:flex; align-items:center; justify-content:space-between; box-shadow: 0 6px 16px rgba(0,0,0,0.10); }
.soft-play { width:40px; height:40px; border-radius:999px; background:#f1f5fd; color:#3b4a66; border:1px solid #cfd7e6; display:inline-flex; align-items:center; justify-content:center; flex:0 0 40px; padding:0; appearance:none; outline:none; }
.btn-primary:hover { filter: brightness(1.05); }
.btn-secondary:hover { filter: brightness(1.05); }
.btn-ghost:hover { background:#1a2230; }
.link-text { cursor:pointer; text-decoration: underline; text-underline-offset: 3px; }
.player { margin-top:20px; background:#111722; border:1px solid #2a2f3a; border-radius:16px; padding:16px; }
.log { color:#93c5fd; font-size:12px; margin-top:8px; }
.chips { display:flex; flex-wrap:wrap; gap:8px; margin-top:8px; }
.chip { background:#ffd9a2; color:#5a3b22; padding:6px 10px; border-radius:999px; font-size:12px; cursor:pointer; }
.cover { width:160px; height:160px; border-radius:999px; background: radial-gradient(circle at 35% 35%, #ffb774, #ffd9a2); margin:0 auto; display:flex; align-items:center; justify-content:center; color:#2b1d10; font-weight:600; }
.auth-wrap { position: fixed; top: 50vh; left: 50%; transform: translate(-50%, -50%); z-index: 100001; background:#111722; padding:24px; border-radius:16px; box-shadow: 0 8px 24px rgba(0,0,0,0.3); width: calc(100% - 48px); max-width: 420px; max-height: calc(100vh - env(safe-area-inset-top, 0px) - env(safe-area-inset-bottom, 0px) - 32px); overflow: auto; }
.auth-mask { position: fixed; top:0; left:0; right:0; bottom:0; background: rgba(0,0,0,0.5); z-index: 100000; touch-action: none; }
input, select, textarea { font-size: 16px; }
image { display: block; }
.tabbar { position: fixed; left:0; right:0; bottom:0; background:#0e1420; border-top:1px solid #2a2f3a; padding:10px 12px; display:flex; gap:8px; justify-content:space-around; z-index:1000; }
.tabbtn { flex:1 1 auto; background:#141a29; color:#cbd0d6; border:1px solid #2a2f3a; border-radius:12px; padding:10px 12px; cursor:pointer; }
.tabbtn.active { background:#2563eb; color:#fff; border-color:#2563eb; }
</style>
