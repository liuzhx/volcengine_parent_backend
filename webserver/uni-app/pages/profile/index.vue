<template>
  <view class="view">
    <view class="panel">
      <view class="title">个人信息</view>
      <view style="margin-top:8px">邮箱：<text>{{ me.email }}</text></view>
      <view style="margin-top:8px">余额：<text>{{ balanceText }}</text></view>
      <view style="margin-top:8px">会员到期：<text>{{ paidUntilText }}</text></view>
      <view style="margin-top:8px">VIP剩余字数：<text>{{ me.vip_quota_left||0 }}</text></view>
      <view style="margin-top:8px">自动续费：<text>{{ me.auto_renew? '已开启':'未开启' }}</text></view>
      <view class="form-row" style="margin-top:12px">
        <input v-model="nickname" placeholder="输入昵称（2-20位中英文或数字）" />
        <button class="btn-secondary" @click="save">保存</button>
        <button class="btn-ghost" @click="cancel">取消</button>
      </view>
    </view>
  </view>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
const API_BASE = null
const me = ref({})
const nickname = ref('')
const balanceText = computed(()=> ((me.value.balance_cents||0)/100).toFixed(2)+'元')
const paidUntilText = computed(()=>{ const ts=me.value.paid_until||0; return ts>0? new Date(ts*1000).toLocaleDateString() : '未开通' })

 function req(url, method, data) { return new Promise((resolve,reject)=>{ uni.request({ url, method, data, header:{'Content-Type':'application/json'}, withCredentials: true, success: resolve, fail: reject }) }) }

async function refreshMe(){ const r=await req('/api/me','GET'); if(r.statusCode>=200&&r.statusCode<300){ me.value=r.data; nickname.value=r.data.nickname||'' } }
async function save(){ if(!/^([A-Za-z0-9\u4e00-\u9fa5]{2,20})$/.test(nickname.value.trim())){ uni.showToast({title:'昵称需为2-20位中英文或数字',icon:'none'}); return } const r=await req('/api/profile/nickname','POST',{nickname:nickname.value.trim()}); if(r.statusCode>=200){ uni.showToast({title:'已保存'}); await refreshMe() } else { uni.showToast({title:'保存失败',icon:'none'}) } }
function cancel(){ uni.navigateBack() }

onMounted(()=> refreshMe())
</script>

<style scoped>
</style>
