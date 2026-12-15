<template>
  <div class="advanced-page">
    <div class="page-header">
      <h2>高级功能</h2>
      <p>数据分析、AI 助手、插件系统、区块链存证、内容管理与开放平台</p>
    </div>

    <el-tabs v-model="activeTab" class="advanced-tabs">
      <!-- 数据分析 -->
      <el-tab-pane label="数据分析" name="analytics">
        <div class="toolbar">
          <el-radio-group v-model="days" @change="loadAnalytics">
            <el-radio-button :value="7">近 7 天</el-radio-button>
            <el-radio-button :value="30">近 30 天</el-radio-button>
            <el-radio-button :value="90">近 90 天</el-radio-button>
          </el-radio-group>
          <el-button type="primary" plain @click="exportAnalytics">导出 CSV</el-button>
        </div>
        <div class="stat-grid" v-loading="analyticsLoading">
          <div class="stat-card" v-for="item in analyticsCards" :key="item.label">
            <div class="stat-value">{{ item.value }}</div>
            <div class="stat-label">{{ item.label }}</div>
          </div>
        </div>
        <el-table :data="trend" class="data-table" height="360">
          <el-table-column prop="date" label="日期" width="140" />
          <el-table-column prop="newUsers" label="新增用户" width="110" />
          <el-table-column prop="newCards" label="新增卡密" width="110" />
          <el-table-column prop="usedCards" label="核销次数" width="110" />
          <el-table-column prop="revenue" label="收入（元）" />
        </el-table>
      </el-tab-pane>

      <!-- AI 助手 -->
      <el-tab-pane label="AI 助手" name="ai">
        <div class="ai-layout">
          <div class="ai-chat-card">
            <div class="chat-messages" ref="chatBox">
              <div v-for="(msg, i) in messages" :key="i" :class="['chat-msg', msg.role]">
                <div class="bubble">{{ msg.content }}</div>
              </div>
              <div v-if="!messages.length" class="chat-empty">
                可以问我：最近销售情况如何？如何提高卡密核销率？推荐一套定价方案。
              </div>
            </div>
            <div class="chat-input">
              <el-input v-model="chatInput" placeholder="输入你的问题..." @keyup.enter="sendChat" />
              <el-button type="primary" :loading="chatLoading" @click="sendChat">发送</el-button>
            </div>
          </div>
          <div class="ai-side">
            <el-card shadow="never">
              <template #header>智能推荐</template>
              <div v-if="recommend">
                <p v-for="(r, i) in recommend.recommendations" :key="i">{{ r }}</p>
                <el-tag v-for="tag in recommend.hotSpecs || []" :key="tag" class="tag">{{ tag }}</el-tag>
              </div>
              <el-empty v-else description="点击下方按钮获取推荐" :image-size="60" />
              <el-button class="full-btn" @click="loadRecommend">获取推荐</el-button>
            </el-card>
            <el-card shadow="never">
              <template #header>经营分析</template>
              <pre class="analysis-box">{{ analysisText }}</pre>
              <el-button class="full-btn" :loading="analysisLoading" @click="loadAnalysis">生成分析</el-button>
            </el-card>
          </div>
        </div>
      </el-tab-pane>

      <!-- 插件系统 -->
      <el-tab-pane label="插件系统" name="plugins">
        <div class="toolbar">
          <el-button type="primary" @click="pluginDialog = true">安装插件</el-button>
          <el-tag type="info" effect="plain">支持事件：{{ hookText }}</el-tag>
        </div>
        <el-table :data="plugins" class="data-table">
          <el-table-column prop="name" label="插件名称" width="180" />
          <el-table-column prop="version" label="版本" width="100" />
          <el-table-column prop="description" label="描述" />
          <el-table-column prop="hookEvents" label="监听事件" width="220" />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-switch :model-value="row.status === 1" @change="togglePlugin(row)" />
            </template>
          </el-table-column>
          <el-table-column label="操作" width="140">
            <template #default="{ row }">
              <el-button link type="danger" @click="deletePlugin(row)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-tab-pane>

      <!-- 区块链 -->
      <el-tab-pane label="区块链存证" name="blockchain">
        <div class="toolbar">
          <el-button type="primary" :loading="anchoring" @click="anchorChain">创建锚定</el-button>
          <el-button @click="verifyChain">校验链完整性</el-button>
          <el-tag v-if="chainVerify" :type="chainVerify.valid ? 'success' : 'danger'">
            {{ chainVerify.valid ? '链路完整' : '链路异常：' + chainVerify.message }}
          </el-tag>
        </div>
        <el-table :data="blocks" class="data-table" height="420">
          <el-table-column prop="height" label="高度" width="80" />
          <el-table-column prop="hash" label="哈希" show-overflow-tooltip />
          <el-table-column prop="prevHash" label="前序哈希" show-overflow-tooltip />
          <el-table-column prop="createdAt" label="时间" width="180" />
        </el-table>
      </el-tab-pane>

      <!-- 内容管理 -->
      <el-tab-pane label="内容管理" name="content">
        <div class="toolbar">
          <el-button type="primary" @click="openSlide()">新建轮播</el-button>
          <el-button @click="openFeature()">新建功能</el-button>
          <el-button @click="loadContent">刷新</el-button>
        </div>
        <el-card shadow="never" style="margin-bottom: 18px">
          <template #header>首页轮播</template>
          <el-table :data="slides" class="data-table">
            <el-table-column label="图片" width="120">
              <template #default="{ row }">
                <el-image v-if="row.imageUrl" :src="row.imageUrl" style="width: 90px; height: 50px" fit="cover" />
                <span v-else class="muted">无</span>
              </template>
            </el-table-column>
            <el-table-column prop="title" label="标题" width="220" />
            <el-table-column prop="description" label="描述" show-overflow-tooltip />
            <el-table-column prop="sortOrder" label="排序" width="80" />
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-switch :model-value="row.status === 1" @change="toggleSlide(row)" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="150">
              <template #default="{ row }">
                <el-button link type="primary" @click="openSlide(row)">编辑</el-button>
                <el-button link type="danger" @click="deleteSlide(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
        <el-card shadow="never">
          <template #header>首页功能特性</template>
          <el-table :data="features" class="data-table">
            <el-table-column prop="icon" label="图标" width="170" />
            <el-table-column prop="title" label="标题" width="180" />
            <el-table-column prop="description" label="描述" show-overflow-tooltip />
            <el-table-column prop="sortOrder" label="排序" width="80" />
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-switch :model-value="row.status === 1" @change="toggleFeature(row)" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="150">
              <template #default="{ row }">
                <el-button link type="primary" @click="openFeature(row)">编辑</el-button>
                <el-button link type="danger" @click="deleteFeature(row)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-tab-pane>

      <!-- 开放平台 -->
      <el-tab-pane label="开放平台" name="platform">
        <div class="toolbar">
          <el-button type="primary" @click="tenantDialog = true">新建租户</el-button>
          <el-button @click="clientDialog = true">创建 OAuth 应用</el-button>
        </div>
        <el-row :gutter="20">
          <el-col :span="12">
            <el-card shadow="never">
              <template #header>租户</template>
              <el-table :data="tenants">
                <el-table-column prop="name" label="名称" />
                <el-table-column prop="code" label="编码" width="120" />
                <el-table-column prop="plan" label="套餐" width="100" />
                <el-table-column prop="status" label="状态" width="80" />
              </el-table>
            </el-card>
          </el-col>
          <el-col :span="12">
            <el-card shadow="never">
              <template #header>OAuth 应用</template>
              <el-table :data="clients">
                <el-table-column prop="name" label="应用名" />
                <el-table-column prop="clientId" label="Client ID" show-overflow-tooltip />
                <el-table-column prop="status" label="状态" width="80" />
              </el-table>
            </el-card>
          </el-col>
        </el-row>
      </el-tab-pane>
    </el-tabs>

    <el-dialog v-model="pluginDialog" title="安装插件" width="520px">
      <el-form :model="pluginForm" label-width="100px">
        <el-form-item label="名称"><el-input v-model="pluginForm.name" /></el-form-item>
        <el-form-item label="版本"><el-input v-model="pluginForm.version" placeholder="1.0.0" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="pluginForm.description" type="textarea" /></el-form-item>
        <el-form-item label="入口地址"><el-input v-model="pluginForm.entryUrl" placeholder="https://example.com/webhook" /></el-form-item>
        <el-form-item label="监听事件">
          <el-select v-model="pluginForm.hookEvents" multiple style="width: 100%">
            <el-option v-for="h in hooks" :key="h" :label="h" :value="h" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pluginDialog = false">取消</el-button>
        <el-button type="primary" @click="createPlugin">确定</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="slideDialog" :title="slideForm.id ? '编辑轮播' : '新建轮播'" width="540px">
      <el-form :model="slideForm" label-width="90px">
        <el-form-item label="标题"><el-input v-model="slideForm.title" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="slideForm.description" type="textarea" /></el-form-item>
        <el-form-item label="图片">
          <div style="display: flex; gap: 10px; width: 100%">
            <el-input v-model="slideForm.imageUrl" placeholder="图片 URL，或点击上传" />
            <el-upload :show-file-list="false" :http-request="uploadSlideImage" accept="image/*">
              <el-button>上传</el-button>
            </el-upload>
          </div>
        </el-form-item>
        <el-form-item label="排序"><el-input-number v-model="slideForm.sortOrder" :min="0" /></el-form-item>
        <el-form-item label="启用"><el-switch v-model="slideForm.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="slideDialog = false">取消</el-button>
        <el-button type="primary" @click="saveSlide">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="featureDialog" :title="featureForm.id ? '编辑功能' : '新建功能'" width="540px">
      <el-form :model="featureForm" label-width="90px">
        <el-form-item label="图标"><el-input v-model="featureForm.icon" placeholder="例如 fas fa-shield-alt" /></el-form-item>
        <el-form-item label="标题"><el-input v-model="featureForm.title" /></el-form-item>
        <el-form-item label="描述"><el-input v-model="featureForm.description" type="textarea" /></el-form-item>
        <el-form-item label="排序"><el-input-number v-model="featureForm.sortOrder" :min="0" /></el-form-item>
        <el-form-item label="启用"><el-switch v-model="featureForm.enabled" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="featureDialog = false">取消</el-button>
        <el-button type="primary" @click="saveFeature">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="tenantDialog" title="新建租户" width="420px">
      <el-form :model="tenantForm" label-width="80px">
        <el-form-item label="名称"><el-input v-model="tenantForm.name" /></el-form-item>
        <el-form-item label="编码"><el-input v-model="tenantForm.code" /></el-form-item>
        <el-form-item label="套餐">
          <el-select v-model="tenantForm.plan" style="width: 100%">
            <el-option label="free" value="free" />
            <el-option label="pro" value="pro" />
            <el-option label="enterprise" value="enterprise" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="tenantDialog = false">取消</el-button>
        <el-button type="primary" @click="createTenant">确定</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="clientDialog" title="创建 OAuth 应用" width="480px">
      <el-form :model="clientForm" label-width="100px">
        <el-form-item label="应用名"><el-input v-model="clientForm.name" /></el-form-item>
        <el-form-item label="回调地址"><el-input v-model="clientForm.redirectUris" placeholder="https://example.com/callback" /></el-form-item>
        <el-form-item label="权限范围"><el-input v-model="clientForm.scopes" placeholder="card:verify,order:read" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="clientDialog = false">取消</el-button>
        <el-button type="primary" @click="createClient">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { ref, reactive, onMounted, computed, nextTick } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { advancedApi, contentApi } from '../services/api.js'

const activeTab = ref('analytics')
const days = ref(30)
const analyticsLoading = ref(false)
const overview = ref({})
const retention = ref({})
const trend = ref([])

const analyticsCards = computed(() => [
  { label: '总用户数', value: overview.value.totalUsers ?? 0 },
  { label: '总卡密数', value: overview.value.totalCards ?? 0 },
  { label: '已核销卡密', value: overview.value.usedCards ?? 0 },
  { label: '总收入（元）', value: overview.value.totalRevenue ?? 0 },
  { label: '7 日留存率', value: (retention.value.retention7d ?? 0) + '%' },
  { label: '复购用户', value: retention.value.repurchaseUsers ?? 0 }
])

const loadAnalytics = async () => {
  analyticsLoading.value = true
  try {
    const [o, t, r] = await Promise.all([
      advancedApi.analyticsOverview(days.value),
      advancedApi.analyticsTrend(days.value),
      advancedApi.analyticsRetention()
    ])
    if (o.success) overview.value = o.data || {}
    if (t.success) trend.value = t.data?.points || t.data || []
    if (r.success) retention.value = r.data || {}
  } finally {
    analyticsLoading.value = false
  }
}

const exportAnalytics = () => {
  const url = `${import.meta.env.VITE_API_BASE_URL || '/api'}/analytics/export?days=${days.value}`
  const token = localStorage.getItem('token')
  fetch(url, { headers: token ? { Authorization: `Bearer ${token}` } : {} })
    .then(res => res.blob())
    .then(blob => {
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = `analytics_${days.value}.csv`
      a.click()
      URL.revokeObjectURL(a.href)
    })
}

const messages = ref([])
const chatInput = ref('')
const chatLoading = ref(false)
const chatBox = ref(null)
const recommend = ref(null)
const analysisText = ref('点击按钮生成经营分析报告')
const analysisLoading = ref(false)

const sendChat = async () => {
  const text = chatInput.value.trim()
  if (!text) return
  messages.value.push({ role: 'user', content: text })
  chatInput.value = ''
  chatLoading.value = true
  try {
    const res = await advancedApi.aiChat(text)
    messages.value.push({ role: 'assistant', content: res.data?.reply || res.message || '暂无回复' })
  } catch (e) {
    messages.value.push({ role: 'assistant', content: 'AI 服务暂时不可用：' + e.message })
  } finally {
    chatLoading.value = false
    await nextTick()
    if (chatBox.value) chatBox.value.scrollTop = chatBox.value.scrollHeight
  }
}

const loadRecommend = async () => {
  const res = await advancedApi.aiRecommend()
  if (res.success) recommend.value = res.data
}

const loadAnalysis = async () => {
  analysisLoading.value = true
  try {
    const res = await advancedApi.aiAnalyze()
    analysisText.value = typeof res.data === 'string' ? res.data : JSON.stringify(res.data, null, 2)
  } finally {
    analysisLoading.value = false
  }
}

const plugins = ref([])
const pluginDialog = ref(false)
const pluginForm = reactive({ name: '', version: '1.0.0', description: '', entryUrl: '', hookEvents: [] })
const hooks = ['card.created', 'card.used', 'order.completed', 'user.registered', 'payment.notify', 'maintenance.start']
const hookText = hooks.join(' / ')

const loadPlugins = async () => {
  const res = await advancedApi.pluginList()
  if (res.success) plugins.value = res.data || []
}

const createPlugin = async () => {
  const res = await advancedApi.pluginCreate(pluginForm)
  if (res.success) {
    ElMessage.success('插件安装成功')
    pluginDialog.value = false
    loadPlugins()
  } else {
    ElMessage.error(res.message || '安装失败')
  }
}

const togglePlugin = async (row) => {
  await advancedApi.pluginToggle(row.id, row.status !== 1)
  loadPlugins()
}

const deletePlugin = async (row) => {
  await ElMessageBox.confirm(`确认删除插件「${row.name}」？`, '提示', { type: 'warning' })
  await advancedApi.pluginDelete(row.id)
  loadPlugins()
}

const blocks = ref([])
const chainVerify = ref(null)
const anchoring = ref(false)

const loadBlocks = async () => {
  const res = await advancedApi.blockchainBlocks(100)
  if (res.success) blocks.value = res.data || []
}

const anchorChain = async () => {
  anchoring.value = true
  try {
    await advancedApi.blockchainAnchor()
    ElMessage.success('锚定成功')
    loadBlocks()
  } finally {
    anchoring.value = false
  }
}

const verifyChain = async () => {
  const res = await advancedApi.blockchainVerify()
  if (res.success) chainVerify.value = res.data
}

const tenants = ref([])
const clients = ref([])
const tenantDialog = ref(false)
const clientDialog = ref(false)
const tenantForm = reactive({ name: '', code: '', plan: 'free' })
const clientForm = reactive({ name: '', redirectUris: '', scopes: '' })

const loadPlatform = async () => {
  const [t, c] = await Promise.all([advancedApi.tenantList(), advancedApi.oauthClientList()])
  if (t.success) tenants.value = t.data || []
  if (c.success) clients.value = c.data || []
}

const createTenant = async () => {
  const res = await advancedApi.tenantCreate(tenantForm)
  if (res.success) {
    ElMessage.success('租户创建成功')
    tenantDialog.value = false
    loadPlatform()
  }
}

const createClient = async () => {
  if (!clientForm.name || !String(clientForm.name).trim()) {
    ElMessage.warning('请输入应用名')
    return
  }
  if (!clientForm.redirectUris || !String(clientForm.redirectUris).trim()) {
    ElMessage.warning('请输入回调地址')
    return
  }
  if (!clientForm.scopes || !String(clientForm.scopes).trim()) {
    ElMessage.warning('请输入权限范围')
    return
  }
  const res = await advancedApi.oauthClientCreate(clientForm)
  if (res.success) {
    ElMessage.success('应用创建成功')
    clientDialog.value = false
    loadPlatform()
  }
}

const slides = ref([])
const features = ref([])
const slideDialog = ref(false)
const featureDialog = ref(false)
const slideForm = reactive({ id: null, title: '', description: '', imageUrl: '', sortOrder: 0, enabled: true })
const featureForm = reactive({ id: null, icon: '', title: '', description: '', sortOrder: 0, enabled: true })

const loadContent = async () => {
  const [s, f] = await Promise.all([contentApi.adminSlides(), contentApi.adminFeatures()])
  if (s.success) slides.value = s.data || []
  if (f.success) features.value = f.data || []
}

const openSlide = (row) => {
  Object.assign(slideForm, row
    ? { id: row.id, title: row.title, description: row.description, imageUrl: row.imageUrl, sortOrder: row.sortOrder || 0, enabled: row.status === 1 }
    : { id: null, title: '', description: '', imageUrl: '', sortOrder: 0, enabled: true })
  slideDialog.value = true
}

const saveSlide = async () => {
  if (!slideForm.title.trim()) { ElMessage.warning('请输入标题'); return }
  const payload = { title: slideForm.title, description: slideForm.description, imageUrl: slideForm.imageUrl, sortOrder: slideForm.sortOrder, status: slideForm.enabled ? 1 : 0 }
  const res = slideForm.id ? await contentApi.updateSlide(slideForm.id, payload) : await contentApi.createSlide(payload)
  if (res.success) { ElMessage.success('保存成功'); slideDialog.value = false; loadContent() } else { ElMessage.error(res.message || '保存失败') }
}

const toggleSlide = async (row) => {
  await contentApi.updateSlide(row.id, { title: row.title, description: row.description, imageUrl: row.imageUrl, sortOrder: row.sortOrder, status: row.status === 1 ? 0 : 1 })
  loadContent()
}

const deleteSlide = async (row) => {
  await ElMessageBox.confirm(`确认删除轮播「${row.title}」？`, '提示', { type: 'warning' })
  await contentApi.deleteSlide(row.id)
  loadContent()
}

const uploadSlideImage = async ({ file }) => {
  const fd = new FormData()
  fd.append('file', file)
  const res = await contentApi.uploadImage(fd)
  if (res.success && res.data?.url) { slideForm.imageUrl = res.data.url; ElMessage.success('上传成功') } else { ElMessage.error(res.message || '上传失败') }
}

const openFeature = (row) => {
  Object.assign(featureForm, row
    ? { id: row.id, icon: row.icon, title: row.title, description: row.description, sortOrder: row.sortOrder || 0, enabled: row.status === 1 }
    : { id: null, icon: '', title: '', description: '', sortOrder: 0, enabled: true })
  featureDialog.value = true
}

const saveFeature = async () => {
  if (!featureForm.title.trim()) { ElMessage.warning('请输入标题'); return }
  const payload = { icon: featureForm.icon, title: featureForm.title, description: featureForm.description, sortOrder: featureForm.sortOrder, status: featureForm.enabled ? 1 : 0 }
  const res = featureForm.id ? await contentApi.updateFeature(featureForm.id, payload) : await contentApi.createFeature(payload)
  if (res.success) { ElMessage.success('保存成功'); featureDialog.value = false; loadContent() } else { ElMessage.error(res.message || '保存失败') }
}

const toggleFeature = async (row) => {
  await contentApi.updateFeature(row.id, { icon: row.icon, title: row.title, description: row.description, sortOrder: row.sortOrder, status: row.status === 1 ? 0 : 1 })
  loadContent()
}

const deleteFeature = async (row) => {
  await ElMessageBox.confirm(`确认删除功能「${row.title}」？`, '提示', { type: 'warning' })
  await contentApi.deleteFeature(row.id)
  loadContent()
}

onMounted(() => {
  loadAnalytics()
  loadPlugins()
  loadBlocks()
  loadPlatform()
  loadContent()
})
</script>

<style scoped>
.advanced-page { padding: 24px; }
.page-header h2 { margin: 0 0 6px; font-size: 24px; color: #1f2937; }
.page-header p { margin: 0 0 18px; color: #6b7280; font-size: 14px; }
.advanced-tabs { background: #fff; border-radius: 12px; padding: 18px; box-shadow: 0 1px 3px rgba(0,0,0,.06); }
.toolbar { display: flex; align-items: center; gap: 12px; margin-bottom: 16px; flex-wrap: wrap; }
.stat-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 14px; margin-bottom: 18px; }
.stat-card { background: linear-gradient(135deg, #eff6ff, #f8fafc); border: 1px solid #e5e7eb; border-radius: 10px; padding: 16px; }
.stat-value { font-size: 24px; font-weight: 700; color: #2563eb; }
.stat-label { margin-top: 4px; color: #6b7280; font-size: 13px; }
.data-table { width: 100%; }
.ai-layout { display: grid; grid-template-columns: 2fr 1fr; gap: 18px; }
.ai-chat-card { border: 1px solid #e5e7eb; border-radius: 12px; display: flex; flex-direction: column; height: 480px; }
.chat-messages { flex: 1; overflow-y: auto; padding: 16px; background: #f9fafb; }
.chat-msg { display: flex; margin-bottom: 10px; }
.chat-msg.user { justify-content: flex-end; }
.bubble { max-width: 76%; padding: 10px 14px; border-radius: 12px; background: #fff; border: 1px solid #e5e7eb; white-space: pre-wrap; }
.chat-msg.user .bubble { background: #2563eb; color: #fff; border-color: #2563eb; }
.chat-empty { color: #9ca3af; text-align: center; padding-top: 120px; }
.chat-input { display: flex; gap: 10px; padding: 12px; border-top: 1px solid #e5e7eb; }
.ai-side { display: flex; flex-direction: column; gap: 14px; }
.full-btn { width: 100%; margin-top: 10px; }
.tag { margin: 4px 6px 0 0; }
.muted { color: #9ca3af; font-size: 12px; }
.analysis-box { white-space: pre-wrap; font-size: 12px; color: #374151; margin: 0; max-height: 220px; overflow: auto; }
@media (max-width: 900px) { .ai-layout { grid-template-columns: 1fr; } }
</style>
