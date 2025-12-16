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
      <view class="pill">请朗读准备好的文本，不超过两分钟</view>
      <button class="btn-primary" @click="start">开始录音</button>
      <button class="btn-secondary" :disabled="!recording" @click="stop">停止并上传</button>
      <text class="log">{{ timerText }}</text>
      <view class="controls" style="margin-top:12px">
        <label>复刻资源</label>
        <picker mode="selector" :range="cloneOptions" @change="onCloneChange"><view class="pill">{{ cloneLabel }}</view></picker>
        <view class="actions" style="margin-top:8px">
          <button class="btn-secondary" @click="queryStatus">查询训练状态</button>
          <button class="btn-primary" @click="toggleAuto">{{ autoRefresh? '停止自动刷新':'开启自动刷新' }}</button>
        </view>
        <pre class="log">{{ statusLog }}</pre>
        <label style="margin-top:8px">别名</label>
        <view style="display:flex; gap:8px">
          <input v-model="alias" placeholder="为该资源设置易记名称" />
          <button class="btn-secondary" @click="saveAlias">保存别名</button>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
let mediaStream
let recorder
const recording = ref(false)
const startTs = ref(0)
const timerText = ref('')
const clones = ref([])
const cloneIndex = ref(0)
const cloneOptions = computed(()=> clones.value.map(v=> v.alias||v.voice_id))
const cloneLabel = computed(()=> cloneOptions.value[cloneIndex.value] || '未选择')
const statusLog = ref('')
const alias = ref('')
const autoRefresh = ref(false)
let statusTimer = null
 
const me = ref({})
function req(url, method, data){ return new Promise((resolve,reject)=>{ uni.request({ url, method, data, header:{'Content-Type':'application/json'}, withCredentials: true, success: resolve, fail: reject }) }) }
const greetText = computed(()=>{
  const n = me.value.nickname || '爸爸'
  const hour = new Date().getHours()
  const hi = hour>=6 && hour<12 ? '早上好' : hour<18 ? '下午好' : '晚上好'
  return hi + '，' + n
})
async function refreshMe(){ try { const r = await req('/api/me','GET'); if (r.statusCode>=200 && r.statusCode<300) { me.value = r.data||{} } } catch {} }
function goEditor(){ uni.navigateTo({ url:'/pages/editor/index' }) }
async function logout(){ try { await req('/api/logout','POST',{}); uni.navigateTo({ url:'/pages/home/index' }) } catch {} }

function tick(){ const sec = Math.floor((Date.now()-startTs.value)/1000); timerText.value = sec+'s' }

async function start(){ try { mediaStream = await navigator.mediaDevices.getUserMedia({ audio:true }); const chunks=[]; recorder = new MediaRecorder(mediaStream); recorder.ondataavailable = e=>{ if(e.data.size>0) chunks.push(e.data) }; recorder.onstop = async ()=>{ const blob = new Blob(chunks,{type:'audio/webm'}); await upload(blob) }; recorder.start(); recording.value=true; startTs.value=Date.now(); setInterval(()=> tick(), 500) } catch(e){ uni.showToast({title:'无法录音',icon:'none'}) } }

async function stop(){ if(recorder){ recorder.stop(); recording.value=false } }

function reqRaw(url, method, data){ return new Promise((resolve,reject)=>{ uni.request({ url, method, data, header:{}, withCredentials: true, success: resolve, fail: reject }) }) }

async function upload(blob){ const spk = currentSpeaker(); if(!spk){ uni.showToast({title:'请先选择复刻资源',icon:'none'}); return } const form = new FormData(); form.append('speaker_id', spk); form.append('language','0'); form.append('file', blob, 'record.webm'); const r = await reqRaw('/api/voiceclone/upload','POST', form); if(r.statusCode>=200 && r.statusCode<300){ uni.showToast({title:'已上传'}) } else { uni.showToast({title:'上传失败',icon:'none'}) } }

function currentSpeaker(){ const arr = clones.value; if(arr.length===0) return ''; const it = arr[cloneIndex.value]||arr[0]; return it.voice_id||'' }
function onCloneChange(e){ cloneIndex.value = Number(e.detail.value) }
async function loadCloneResources(){ try { const meResp = await req('/api/me','GET'); if (meResp.statusCode>=200 && meResp.statusCode<300) { me.value = meResp.data||{} } } catch {} const r = await req('/api/clone_resources','GET'); if(r.statusCode>=200){ const all = r.data.resources||[]; const m = me.value||{}; const list = all.filter(x=>{ if(!m.paid) return false; if(m.clone_voice_id) return x.voice_id===m.clone_voice_id; return x.status==='未上传数据' }); clones.value = list; if (cloneIndex.value>=list.length) cloneIndex.value = 0 } }
async function queryStatus(){ const spk = currentSpeaker(); if(!spk){ uni.showToast({title:'未选择资源',icon:'none'}); return } const r = await req('/api/voiceclone/status','POST', { speaker_id: spk, language: 0 }); statusLog.value = (typeof r.data==='string'? r.data : JSON.stringify(r.data,null,2)); const h = r.header||{}; const rem = h['X-Parsed-Remaining']; if(rem!==undefined){ uni.showToast({ title: '剩余次数：'+rem }) } }
async function saveAlias(){ const spk = currentSpeaker(); if(!spk){ uni.showToast({title:'未选择资源',icon:'none'}); return } const r = await req('/api/speaker_alias','POST',{ voice_id: spk, alias: alias.value.trim() }); if(r.statusCode>=200){ uni.showToast({ title:'已保存别名' }); await loadCloneResources() } else { uni.showToast({ title:'保存失败', icon:'none' }) } }
function toggleAuto(){ autoRefresh.value = !autoRefresh.value; if(autoRefresh.value){ startStatusAuto() } else { stopStatusAuto() } }
function startStatusAuto(){ if(statusTimer) clearInterval(statusTimer); statusTimer = setInterval(()=>{ queryStatus() }, 20000) }
function stopStatusAuto(){ if(statusTimer){ clearInterval(statusTimer); statusTimer=null } }

onMounted(()=> { refreshMe(); loadCloneResources(); statusLog.value=''; alias.value=''; })
onUnmounted(()=> { stopStatusAuto() })
</script>

<style scoped>
</style>
