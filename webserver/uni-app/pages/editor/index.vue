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
          <button class="btn-primary" @click="beginMake">开始制作</button>
        </view>
      </view>
    </view>
    <view class="controls">
      <label>声音来源</label>
      <select @change="onSourceNativeChange">
        <option value="preset" :selected="source==='preset'">系统音色</option>
        <option value="clone" :selected="source==='clone'">我的声音</option>
      </select>
      <label>选择音色</label>
      <select @change="onVoiceNativeChange">
        <option v-for="(opt,i) in voiceOptions" :key="i" :value="i" :selected="i===voiceIndex">{{ opt }}</option>
      </select>
      <view class="slider">
        <label>语速 <span>{{ speed.toFixed(1) }}x</span></label>
        <slider :value="speed" min="0.5" max="2.0" step="0.1" @change="e=>speed=e.detail.value" />
      </view>
    </view>
    <view class="editor">
      <textarea v-model="text" ref="textAreaEl" rows="8" placeholder="输入一段《西游记》或选择下方快捷话题"></textarea>
      <view class="chars"><text>{{ charCount }}</text> chars</view>
    </view>
  <view class="chips">
    <text class="chip" @click="quick('睡前故事')">睡前故事</text>
    <text class="chip" @click="quick('冒险故事')">冒险故事</text>
    <text class="chip" @click="quick('温暖回忆')">温暖回忆</text>
  </view>
  <view class="actions">
    <button class="btn-primary" :disabled="!canGenerate" @click="generate">朗读</button>
  </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'

const text = ref('')
const textAreaEl = ref(null)
const charCount = computed(()=> (text.value||'').length )
const speed = ref(1.0)
const source = ref('preset')
 
const voices = ref([])
const clones = ref([])
const voiceType = ref('')
const voiceOptions = computed(()=> {
  if (source.value==='preset') {
    return (voices.value||[]).map(v=> v.name || v.voice_type || '')
  }
    return (clones.value||[]).map(v=> v.alias || v.voice_id || '')
})
 
const voiceIndex = ref(0)
const canGenerate = computed(()=> {
  const hasText = (text.value||'').trim().length>0
  const list = source.value==='preset'? voices.value : clones.value
  const chosen = list[voiceIndex.value]
  const vt = (source.value==='preset'
    ? ((chosen && chosen.voice_type) || '')
    : ((chosen && chosen.voice_id) || '')
  )
  return hasText && vt!==''
})
const myVoiceId = ref('')
const aliasList = ref([])
const me = ref({})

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
function beginMake(){ try { if (textAreaEl.value) textAreaEl.value.focus() } catch {} }
async function logout(){ try { await req('/api/logout','POST',{}); uni.navigateTo({ url:'/pages/home/index' }) } catch {} }

async function loadVoices() {
  const r = await req('/api/voices','GET')
  if (r.statusCode>=200 && r.statusCode<300) {
    voices.value = r.data.voices || []
  }
  const me = await req('/api/me','GET')
  if (me.statusCode>=200 && me.statusCode<300) {
    myVoiceId.value = (me.data && me.data.clone_voice_id) || ''
  } else {
    myVoiceId.value = ''
  }
  const sa = await req('/api/speaker_alias','GET')
  if (sa.statusCode>=200 && sa.statusCode<300) {
    aliasList.value = (sa.data && sa.data.aliases) || []
  } else {
    aliasList.value = []
  }
  const found = aliasList.value.find(a=> a.voice_id===myVoiceId.value)
  clones.value = myVoiceId.value ? [{ voice_id: myVoiceId.value, alias: found ? found.alias : '' }] : []
  if (source.value==='preset' && voices.value.length>0) { voiceIndex.value = 0 }
  if (source.value==='clone' && clones.value.length>0) { voiceIndex.value = 0 }
}

 
function onSourceNativeChange(e) {
  source.value = e.target.value==='clone'? 'clone' : 'preset'
  if (source.value==='clone' && clones.value.length===0) {
    uni.showToast({ title:'当前账号尚未绑定克隆音色', icon:'none' })
  }
}
function onVoiceNativeChange(e) { voiceIndex.value = Number(e.target.value) }

function quick(kind) { text.value = kind + '：今天我们来讲一个有趣的故事。' }

async function generate() {
  const chosen = source.value==='preset' ? (voices.value[voiceIndex.value]||{}) : (clones.value[voiceIndex.value]||{})
  voiceType.value = source.value==='preset' ? (chosen.voice_type||'') : (chosen.voice_id||'')
  if (!voiceType.value) { uni.showToast({ title:'请先选择音色', icon:'none' }); return }
  if (!(text.value||'').trim()) { uni.showToast({ title:'请输入要朗读的文本', icon:'none' }); return }
  const ab = await req('/api/tts','POST',{ text: text.value, voice_type: voiceType.value, speed: speed.value, encoding: 'wav' }, 'arraybuffer')
  if (ab.statusCode>=200 && ab.statusCode<300) {
    const blob = new Blob([ab.data], { type:'audio/wav' })
    const url = URL.createObjectURL(blob)
    const h = ab.header||{}
    const chars = h['X-Chars']||'0'
    const cost = h['X-Cost-Cents']||'0'
    uni.navigateTo({ url:'/pages/player/index?src='+encodeURIComponent(url)+'&text='+encodeURIComponent(text.value)+'&chars='+chars+'&cost='+cost+'&voice='+encodeURIComponent(voiceType.value)+'&speed='+speed.value })
  } else {
    uni.showToast({ title:'生成失败', icon:'none' })
  }
}

onMounted(()=>{ refreshMe(); loadVoices() })
</script>

<style scoped>
</style>
