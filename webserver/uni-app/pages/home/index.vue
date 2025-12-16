<template>
  <view>
    <view v-if="!authed">
      <view class="auth-mask"></view>
      <view class="auth-wrap">
        <view class="controls">
          <view class="form-group">
            <label>邮箱</label>
            <input v-model="email" placeholder="you@example.com" />
          </view>
          <view class="form-group">
            <label>密码</label>
            <input v-model="password" type="password" placeholder="不少于6位" />
          </view>
          <view v-if="showNick" class="form-group">
            <label>昵称</label>
            <input v-model="nickname" placeholder="例如：爸爸、妈妈或你的名字" />
          </view>
          <view class="actions" style="margin-top:8px">
            <button class="btn-secondary" @click="doLogin">登录</button>
            <button class="btn-primary" @click="doRegister">注册</button>
          </view>
          <view class="log">{{ authMsg }}</view>
        </view>
      </view>
    </view>

    <view v-else>
      <view v-if="showPayModal" class="auth-mask" @click="closePayModal"></view>
      <view v-if="showPayModal" class="auth-wrap">
        <view style="display:flex; justify-content:space-between; align-items:center">
          <view class="title">微信扫码支付</view>
          <button class="btn-icon" @click="closePayModal">关闭</button>
        </view>
        <view style="margin-top:12px; display:flex; justify-content:center">
          <image :src="payQRCodeUrl" style="width:220px;height:220px" mode="aspectFit" />
        </view>
        <view class="log" style="text-align:center; margin-top:8px">剩余时间：{{ payCountDown }}s</view>
        <view class="actions" style="margin-top:12px; justify-content:center">
          <button class="btn-secondary" @click="copyPayLink">复制支付链接</button>
        </view>
      </view>

      <view class="hero">
        <view style="display:flex; justify-content:space-between; align-items:center">
          <view class="greet" @click="goProfile">{{ greetText }}</view>
          <button class="btn-icon" @click="logout">退出</button>
        </view>
        <view class="card-list">
          <view class="card">
            <view>
              <view class="title">新建故事</view>
              <view class="pill">两分钟录音，生成爸爸声</view>
            </view>
            <button class="btn-primary" @click="goCapture">开始</button>
          </view>
        </view>
      </view>

      <view class="view">
        <view class="panel">
          <view style="display:flex; justify-content:space-between; align-items:center">
            <view class="link-text" @click="goProfile">{{ me.email }}</view>
            <view>{{ balanceText }}</view>
          </view>
          <view v-if="renewNotice" class="pill" style="margin-top:8px">{{ renewNotice }}</view>
        <view class="panel inner-panel" style="margin-top:12px">
          <view class="form-row pay-box">
            <view class="select-box">
              <picker mode="selector" :range="plans" @change="onPlanChange"><view class="select-label">{{ planLabel }}</view></picker>
            </view>
            <input v-if="planValue==='topup'" v-model.number="topupAmount" type="number" placeholder="充值金额（元）" />
            <button class="btn-secondary" @click="createOrder">支付</button>
          </view>
        </view>
        </view>

      <view class="panel" style="margin-top:12px">
        <view style="display:flex; justify-content:space-between; align-items:center">
          <view class="title">故事库</view>
          <view class="pill">示例</view>
        </view>
          <view class="card-list">
            <view class="soft-card">
              <view><view class="title">三只小猪</view></view>
              <button class="soft-play" @click="playSample('三只小猪从前住在森林里，盖房子迎接风雨。')">▶</button>
            </view>
            <view class="soft-card">
              <view><view class="title">西游记·片段</view></view>
              <button class="soft-play" @click="playSample('话说齐天大圣孙悟空，云游四海，翻江倒海，神通广大。')">▶</button>
            </view>
          </view>
        </view>
      </view>

      <view class="panel" style="margin-top:12px">
        <view style="display:flex; justify-content:space-between; align-items:center">
          <view style="display:flex; align-items:center; gap:8px">
            <view class="title">我的作品</view>
            <view class="pill">{{ localItems.length }}</view>
          </view>
          <view style="display:flex; align-items:center; gap:8px">
            <button class="toolbar-btn" @click="prevItem" title="上一个">◀</button>
            <button class="toolbar-btn" @click="nextItem" title="下一个">▶</button>
          </view>
        </view>
        <view style="margin-top:8px">
          <view v-if="currentItem">
            <view style="display:flex; align-items:center; gap:8px; flex-wrap:wrap">
              <view class="pill">{{ currentItem.voice||'默认' }}</view>
              <view class="pill">{{ Number(currentItem.speed||1).toFixed(1) }}x</view>
              <view class="pill">{{ currentItem.chars||0 }} chars</view>
              <view class="pill">{{ Number(currentItem.cost||0)/100 }}元</view>
            </view>
            <view class="form-row" style="margin-top:8px">
              <input v-model="currentName" placeholder="作品名称" />
              <button class="btn-secondary" @click="saveRename">保存重命名</button>
              <button class="btn-ghost" @click="deleteItem">删除</button>
            </view>
            <view class="editor" style="margin-top:12px">
              <textarea :value="currentItem.text" rows="6" readonly></textarea>
            </view>
            <view class="actions" style="margin-top:8px">
              <button class="btn-secondary" @click="playLocal">播放</button>
            </view>
          </view>
          <view v-else class="log">暂无本地作品</view>
        </view>
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'

const authed = ref(false)
const email = ref('')
const password = ref('')
const nickname = ref('')
const showNick = ref(false)
const authMsg = ref('')
const me = ref({})

const greetText = computed(()=>{
  const n = me.value.nickname || '爸爸'
  const hour = new Date().getHours()
  const hi = hour>=6 && hour<12 ? '早上好' : hour<18 ? '下午好' : '晚上好'
  return hi + '，' + n + '！'
})
const balanceText = computed(()=>{
  const bal = ((me.value.balance_cents||0)/100).toFixed(2)
  return bal + '元'
})
const renewNotice = computed(()=>{
  const paidUntil = me.value.paid_until||0
  if (paidUntil>0) {
    const d = new Date(paidUntil*1000).toLocaleDateString()
    return '会员到期：' + d
  }
  return ''
})
  const plans = ['开通月度套餐（9.9元）','充值余额（按字计费）']
  const planValue = ref('monthly')
  const planLabel = computed(()=> planValue.value==='monthly'?plans[0]:plans[1])
  const topupAmount = ref(1)
  const polling = ref(false)
  let pollTimer = null
  const showPayModal = ref(false)
  const payQRCodeUrl = ref('')
  const payOrderId = ref('')
  const payCountDown = ref(120)
  let payTickTimer = null

  // 作品库
  const localItems = ref([])
  const localIndex = ref(0)
  const currentItem = computed(()=> localItems.value[localIndex.value] || null)
  const currentName = ref('')

function req(url, method, data, respType) {
  return new Promise((resolve,reject)=>{
    uni.request({ url, method, data, header:{'Content-Type':'application/json'}, responseType: respType||'text', withCredentials: true, success: resolve, fail: reject })
  })
}

async function refreshMe() {
  authMsg.value=''
  try {
    const res = await req('/api/me','GET')
    if (res.statusCode>=200 && res.statusCode<300) {
      me.value = res.data
      authed.value = true
    } else {
      authed.value = false
    }
  } catch {
    authed.value = false
  }
}

async function doLogin() {
  authMsg.value=''
  try {
    const r = await req('/api/login','POST',{email: email.value.trim(), password: password.value.trim()})
    if (r.statusCode>=200 && r.statusCode<300) {
      await refreshMe()
    } else {
      authMsg.value = typeof r.data==='string'? r.data: '登录失败'
    }
  } catch(e) { authMsg.value = '网络错误' }
}

async function doRegister() {
  authMsg.value=''
  try {
    const r = await req('/api/register','POST',{email: email.value.trim(), password: password.value.trim(), nickname: nickname.value.trim()})
    if (r.statusCode>=200 && r.statusCode<300) {
      showNick.value=false
      await refreshMe()
    } else {
      authMsg.value = typeof r.data==='string'? r.data: '注册失败'
      showNick.value = true
    }
  } catch(e) { authMsg.value = '网络错误'; showNick.value=true }
}

async function logout() {
  await req('/api/logout','POST',{})
  authed.value=false
}

function onPlanChange(e) {
  const idx = e.detail.value
  planValue.value = idx==0? 'monthly':'topup'
}

  async function createOrder() {
    const body = { plan: planValue.value, amount: topupAmount.value }
    const r = await req('/api/orders/create','POST',body)
    if (r.statusCode>=200 && r.statusCode<300) {
      const o = r.data
      openPayModal(o.code_url, o.order_id)
      startPoll(o.order_id)
    } else {
      uni.showToast({ title:'下单失败', icon:'none' })
    }
  }

  function openPayModal(codeUrl, orderId) {
    showPayModal.value = true
    payOrderId.value = orderId
    payQRCodeUrl.value = 'https://api.qrserver.com/v1/create-qr-code/?size=220x220&data=' + encodeURIComponent(codeUrl)
    payCountDown.value = 120
    if (payTickTimer) clearInterval(payTickTimer)
    payTickTimer = setInterval(()=>{
      payCountDown.value -= 1
      if (payCountDown.value <= 0) { closePayModal() }
    }, 1000)
  }
  function closePayModal() { showPayModal.value=false; if (payTickTimer) { clearInterval(payTickTimer); payTickTimer=null } }
  function copyPayLink(){ const u = payQRCodeUrl.value; const idx = u.indexOf('data='); const link = idx>0? decodeURIComponent(u.substring(idx+5)) : ''; if(!link){ uni.showToast({title:'无效链接',icon:'none'}) } else { uni.setClipboardData({ data: link, success(){ uni.showToast({ title:'已复制' }) } }) } }

  function startPoll(orderId) {
    if (pollTimer) clearInterval(pollTimer)
    polling.value = true
    let elapsed = 0
    pollTimer = setInterval(async ()=>{
      elapsed += 2000
      try {
        const r = await req('/api/orders/status?order_id='+encodeURIComponent(orderId),'GET')
        if (r.statusCode>=200 && r.statusCode<300 && r.data && r.data.status==='paid') {
          clearInterval(pollTimer); polling.value=false
          uni.showToast({ title:'支付成功' })
          await refreshMe()
          closePayModal()
        }
      } catch {}
      if (elapsed >= 120000) { clearInterval(pollTimer); polling.value=false }
    }, 2000)
  }

  // 本地作品库
  function loadLocalLib(){ try { const s = uni.getStorageSync('localLib')||'[]'; localItems.value = JSON.parse(s); const it = localItems.value[localIndex.value]; currentName.value = (it && it.name) || '' } catch { localItems.value=[]; currentName.value='' } }
  function prevItem(){ if(localItems.value.length===0) return; localIndex.value = (localIndex.value - 1 + localItems.value.length) % localItems.value.length }
  function nextItem(){ if(localItems.value.length===0) return; localIndex.value = (localIndex.value + 1) % localItems.value.length }
  function playLocal(){ const it=currentItem.value; if(!it) return; uni.navigateTo({ url:'/pages/player/index?src='+encodeURIComponent(it.dataUrl)+'&text='+encodeURIComponent(it.text)+'&chars='+(it.chars||'0')+'&cost='+(it.cost||'0')+'&voice='+encodeURIComponent(it.voice||'')+'&speed='+(it.speed||'1.0') }) }
  function saveRename(){ const it=currentItem.value; if(!it) return; it.name = currentName.value.trim()||''; const arr=[...localItems.value]; arr[localIndex.value] = it; localItems.value = arr; uni.setStorageSync('localLib', JSON.stringify(arr)); uni.showToast({ title:'已重命名' }) }
  function deleteItem(){ const it=currentItem.value; if(!it) return; const arr=[...localItems.value]; arr.splice(localIndex.value,1); localItems.value=arr; if(localIndex.value>=arr.length) localIndex.value=Math.max(0, arr.length-1); uni.setStorageSync('localLib', JSON.stringify(arr)); currentName.value=''; uni.showToast({ title:'已删除' }) }

  async function playSample(text) {
  const safeVoice = 'zh_male_m191_uranus_bigtts'
  const ab = await req('/api/tts','POST',{ text, voice_type: safeVoice, encoding: 'wav' }, 'arraybuffer')
  if (ab.statusCode>=200 && ab.statusCode<300) {
    const blob = new Blob([ab.data], { type:'audio/wav' })
    const url = URL.createObjectURL(blob)
    const h = ab.header||{}
    const chars = h['X-Chars']||'0'
    const cost = h['X-Cost-Cents']||'0'
    uni.navigateTo({ url:'/pages/player/index?src='+encodeURIComponent(url)+'&text='+encodeURIComponent(text)+'&chars='+chars+'&cost='+cost+'&voice='+encodeURIComponent(safeVoice) })
  } else {
    uni.showToast({ title:'生成失败', icon:'none' })
  }
}

  function goCapture() { uni.navigateTo({ url:'/pages/capture/index' }) }
  function goProfile() { uni.navigateTo({ url:'/pages/profile/index' }) }

  onMounted(()=>{ refreshMe(); loadLocalLib() })
</script>

<style scoped>
</style>
