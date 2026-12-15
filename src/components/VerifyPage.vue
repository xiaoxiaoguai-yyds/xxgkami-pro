<template>
  <div class="verify-page">
    <div class="verify-card">
      <div class="verify-header">
        <button class="back-btn" @click="$emit('back-home')">← 返回首页</button>
        <h1>卡密验证</h1>
        <p>输入您的卡密完成验证，时间卡支持重复验证，次数卡每次扣除一次。</p>
      </div>

      <div class="verify-form">
        <label>卡密</label>
        <textarea v-model="form.cardKey" rows="3" placeholder="请输入卡密（支持高级加密卡密）" />

        <label>设备 ID <span class="optional">（可选，留空自动生成）</span></label>
        <input v-model="form.deviceId" placeholder="例如：PC-001" />

        <label>机器码 <span class="optional">（可选）</span></label>
        <input v-model="form.machineCode" placeholder="绑定机器时填写" />

        <button class="verify-btn" :disabled="loading" @click="submit">
          {{ loading ? '验证中...' : '立即验证' }}
        </button>
      </div>

      <div v-if="result" class="verify-result" :class="result.success ? 'ok' : 'error'">
        <h3>{{ result.success ? '验证成功' : '验证失败' }}</h3>
        <p>{{ result.success ? '卡密验证成功，祝您使用愉快。' : result.message }}</p>
        <dl v-if="result.success && result.data">
          <div><dt>卡密类型</dt><dd>{{ result.data.card_type === 'count' ? '次数卡' : '时间卡' }}</dd></div>
          <div v-if="result.data.card_type === 'count'"><dt>剩余次数</dt><dd>{{ result.data.remaining_count }}</dd></div>
          <div v-if="result.data.expire_time"><dt>到期时间</dt><dd>{{ result.data.expire_time }}</dd></div>
          <div v-if="result.data.machine_code"><dt>机器码</dt><dd>{{ result.data.machine_code }}</dd></div>
        </dl>
      </div>
    </div>
  </div>
</template>

<script setup>
import { reactive, ref } from 'vue'
import { cardApi } from '../services/api.js'

defineEmits(['back-home'])
const form = reactive({ cardKey: '', deviceId: '', machineCode: '' })
const loading = ref(false)
const result = ref(null)

const submit = async () => {
  if (!form.cardKey.trim()) {
    result.value = { success: false, message: '请输入卡密' }
    return
  }
  loading.value = true
  result.value = null
  try {
    const res = await cardApi.useCard(
      form.cardKey.trim(),
      form.deviceId.trim() || `web-${Date.now()}`,
      '',
      form.machineCode.trim()
    )
    result.value = res
  } catch (error) {
    result.value = { success: false, message: error.message || '验证失败' }
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.verify-page { min-height: 100vh; display: flex; align-items: center; justify-content: center; background: linear-gradient(135deg, #eef4ff 0%, #f8fbff 50%, #eef8f3 100%); padding: 24px; }
.verify-card { width: 100%; max-width: 560px; background: #fff; border-radius: 20px; box-shadow: 0 24px 70px rgba(37, 99, 235, .12); padding: 32px; }
.back-btn { border: 0; background: transparent; color: #2563eb; cursor: pointer; padding: 0; margin-bottom: 12px; font-size: 14px; }
.verify-header h1 { margin: 0 0 8px; color: #1e293b; }
.verify-header p { margin: 0 0 24px; color: #64748b; font-size: 14px; line-height: 1.6; }
.verify-form label { display: block; margin: 16px 0 8px; font-weight: 600; color: #334155; font-size: 14px; }
.verify-form .optional { font-weight: 400; color: #94a3b8; }
.verify-form textarea, .verify-form input { width: 100%; box-sizing: border-box; border: 1px solid #dbe4f0; border-radius: 10px; padding: 12px 14px; font-size: 14px; outline: none; transition: border-color .2s; }
.verify-form textarea:focus, .verify-form input:focus { border-color: #2563eb; }
.verify-btn { width: 100%; margin-top: 24px; border: 0; border-radius: 10px; padding: 14px; font-size: 16px; font-weight: 600; color: #fff; background: linear-gradient(135deg, #2563eb, #1d4ed8); cursor: pointer; }
.verify-btn:disabled { opacity: .65; cursor: not-allowed; }
.verify-result { margin-top: 24px; border-radius: 12px; padding: 18px; }
.verify-result.ok { background: #ecfdf5; border: 1px solid #a7f3d0; }
.verify-result.error { background: #fef2f2; border: 1px solid #fecaca; }
.verify-result h3 { margin: 0 0 8px; }
.verify-result p { margin: 0; color: #475569; }
.verify-result dl { margin: 14px 0 0; }
.verify-result dl div { display: flex; justify-content: space-between; padding: 6px 0; border-bottom: 1px dashed rgba(100,116,139,.2); font-size: 14px; }
.verify-result dt { color: #64748b; }
.verify-result dd { margin: 0; color: #0f172a; font-weight: 600; }
</style>
