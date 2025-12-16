<template>
  <view class="view">
    <view class="panel">
      <text>正在跳转首页…</text>
    </view>
  </view>
</template>

<script setup>
import { onMounted } from 'vue'
onMounted(()=>{ try { uni.switchTab({ url:'/pages/home/index' }) } catch { uni.reLaunch({ url:'/pages/home/index' }) } })
</script>

<style scoped>
</style>
