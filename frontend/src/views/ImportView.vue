<template>
  <div class="wb-view">
    <div class="wb-view-head">
      <h2 class="wb-view-title">工具导入</h2>
      <span class="wb-view-note">从网关当前开放模型清单，一键写入 WorkBuddy / CodeBuddy / Qoder 客户端</span>
    </div>

    <div class="wb-card">
      <div class="wb-card-title">
        导入说明
        <span class="wb-view-note"> · 清单来源为 GET /v1/models（已剔除关闭项，含 opencode / trae / mm）</span>
      </div>
      <div class="iv-note">
        <p class="iv-line">· 目标 base_url：<code>{{ baseUrl || '—' }}</code></p>
        <p class="iv-line">· 导入前会备份目标配置为 <code>*.bak</code>，失败自动回滚；清理指向本网关同一地址（协议+主机+端口，含 <code>/v1</code>、<code>/opencode/v1</code> 等路径）的旧条目与 <code>wb2a:</code> 前缀残留，其他网关/外部来源保留。</p>
        <p class="iv-line">· 导入后请关闭并重启目标客户端，避免运行态内存覆写配置。</p>
        <p class="iv-line iv-warn">· 工具若正在运行，配置可能被其内存态覆写；请关闭客户端后重导再启动。</p>
      </div>
    </div>

    <div class="wb-card" style="margin-top: 12px">
      <div class="wb-card-title">
        选择域
        <span class="wb-view-note"> · 仅导入所选域中已激活的模型（未列出的域当前无激活模型）</span>
      </div>
      <div class="iv-realms">
        <label v-for="r in realms" :key="r.id" class="iv-realm-option">
          <input v-model="selectedRealms" type="checkbox" :value="r.id" />
          {{ realmLabel(r.id) }} <span class="wb-view-note">（{{ r.count }}）</span>
        </label>
        <button class="wb-btn" type="button" :disabled="allRealmsSelected" @click="selectAllRealms">
          {{ allRealmsSelected ? '已全选' : '全选' }}
        </button>
      </div>
      <div v-if="!realms.length" class="wb-view-note">当前没有可用域（网关模型清单为空）。</div>
      <p v-if="realms.length && !selectedRealms.length" class="iv-line iv-warn">请至少选择一个域。</p>
    </div>

    <div class="wb-card" style="margin-top: 12px">
      <div class="wb-card-title">选择目标工具</div>
      <div class="iv-targets">
        <button
          v-for="t in targets"
          :key="t.id"
          class="iv-target"
          :class="{ 'iv-target-active': selected === t.id }"
          @click="selectTarget(t.id)"
        >
          <span class="iv-target-title">{{ t.label }}</span>
          <span class="iv-target-meta">{{ t.kind === 'workbuddy' ? 'models.json' : 'settings.json' }} · {{ t.description }}</span>
          <span class="iv-target-path">{{ t.config_path }}</span>
          <span class="iv-target-detect" :class="t.detected ? 'iv-ok' : 'iv-muted'">{{ t.detected ? '已检测到配置' : '未检测到（将新建）' }}</span>
        </button>
      </div>
      <div v-if="!targets.length" class="wb-view-note">目标工具列表加载中或不可用。</div>

      <div v-if="isQoder" class="iv-contexts">
        <div class="iv-context-title">
          Qoder 上下文长度
          <span class="wb-view-note">默认 1M，可同时选择多个档位</span>
        </div>
        <div class="iv-context-options">
          <label v-for="option in contextWindowOptions" :key="option.value" class="iv-context-option">
            <input v-model="contextWindows" type="checkbox" :value="option.value" />
            {{ option.label }}
          </label>
          <button class="wb-btn" type="button" :disabled="allContextWindowsSelected" @click="selectAllContextWindows">
            {{ allContextWindowsSelected ? '已全选' : '全选' }}
          </button>
        </div>
        <p class="iv-line">每个模型会按所选档位生成独立配置，模型 ID 保持不变。</p>
        <p v-if="!contextWindows.length" class="iv-line iv-warn">请至少选择一个上下文长度。</p>
      </div>

      <div class="iv-actions">
        <button class="wb-btn wb-btn-primary" :disabled="importDisabled" @click="runImport">
          {{ running ? '导入中…' : '一键导入' }}
        </button>
        <span v-if="result" class="iv-result" :class="result.ok ? 'iv-ok' : 'iv-err'">
          {{ result.ok ? `移除旧 ${result.removed_old} · 新增 ${result.added} · 总数 ${result.total}` : (result.error || '导入失败') }}
        </span>
      </div>
      <div v-if="result?.ok" class="iv-restart">已写入 {{ result.config_path }}，请关闭并重启 {{ targetLabel }} 后生效。</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '@/api/client'
import type { ImportRealm, ImportTargetsResponse, ImportRunRequest, ImportRunResponse } from '@/api/types'
import { usePanelStore } from '@/stores/panel'

const panel = usePanelStore()
const contextWindowOptions = [
  { label: '200K', value: 200_000 },
  { label: '400K', value: 400_000 },
  { label: '1M', value: 1_000_000 },
]
/** 已知域的展示名；未知域（如自定义 mm 分组）回退显示原始 id。 */
const REALM_LABELS: Record<string, string> = {
  cn: 'WorkBuddy 国内',
  global: 'WorkBuddy 国际',
  trae: 'Trae',
  minimax: 'MiniMax Code',
  mm: 'MiniMax 开放平台',
  opencode: 'OpenCode',
  'qoder-cn': 'Qoder 国内',
  'qoder-intl': 'Qoder 国际',
}
const targets = ref<ImportTargetsResponse['targets']>([])
const realms = ref<ImportRealm[]>([])
const baseUrl = ref('')
const selected = ref('')
const selectedRealms = ref<string[]>([])
const contextWindows = ref<number[]>([1_000_000])
const running = ref(false)
const result = ref<ImportRunResponse | null>(null)

const selectedTarget = computed(() => targets.value.find((t) => t.id === selected.value))
const targetLabel = computed(() => selectedTarget.value?.label || selected.value)
const isQoder = computed(() => selectedTarget.value?.kind === 'qoder')
const allContextWindowsSelected = computed(() => contextWindows.value.length === contextWindowOptions.length)
const allRealmsSelected = computed(() => realms.value.length > 0 && selectedRealms.value.length === realms.value.length)
const importDisabled = computed(
  () => !selected.value || running.value || !selectedRealms.value.length || (isQoder.value && !contextWindows.value.length),
)

function selectTarget(id: string): void {
  selected.value = id
  result.value = null
}

function selectAllContextWindows(): void {
  contextWindows.value = contextWindowOptions.map((option) => option.value)
}

function selectAllRealms(): void {
  selectedRealms.value = realms.value.map((r) => r.id)
}

function realmLabel(id: string): string {
  return REALM_LABELS[id] || id
}

onMounted(async () => {
  panel.beginLoad()
  try {
    const d = await api<ImportTargetsResponse>('import/targets')
    targets.value = d.targets || []
    realms.value = d.realms || []
    // 默认全选所有域（保持原有「全部导入」行为）；模型清单为空时无可选域。
    selectedRealms.value = realms.value.map((r) => r.id)
    baseUrl.value = d.base_url || ''
    if (targets.value.length) selected.value = targets.value[0].id
  } catch (e) {
    panel.setError((e as Error).message)
  } finally {
    panel.endLoad()
  }
})

async function runImport(): Promise<void> {
  if (importDisabled.value) return
  running.value = true
  result.value = null
  try {
    const payload: ImportRunRequest = { target: selected.value, realms: [...selectedRealms.value] }
    if (isQoder.value) payload.context_windows = [...contextWindows.value]
    const r = await api<ImportRunResponse>('import/run', {
      method: 'POST',
      body: JSON.stringify(payload),
    })
    result.value = r
    if (!r.ok) panel.setError(r.error || '导入失败')
  } catch (e) {
    panel.setError((e as Error).message)
    result.value = { ok: false, removed_old: 0, added: 0, total: 0, restart_hint: false, config_path: '', error: (e as Error).message }
  } finally {
    running.value = false
  }
}
</script>

<style scoped>
.iv-note { color: var(--ink-2); font-size: 12.5px; display: flex; flex-direction: column; gap: 6px; }
.iv-line { margin: 0; }
.iv-warn { color: var(--warn, #b8860b); }
code { font-family: ui-monospace, monospace; color: var(--accent); }
.iv-targets { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 10px; margin-top: 12px; }
.iv-target { display: flex; flex-direction: column; gap: 4px; text-align: left; padding: 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-1); color: var(--ink-1); cursor: pointer; }
.iv-target:hover { border-color: var(--accent); }
.iv-target-active { border-color: var(--accent); box-shadow: 0 0 0 1px var(--accent) inset; }
.iv-target-title { font-weight: 600; }
.iv-target-meta, .iv-target-path { font-size: 11.5px; color: var(--ink-3); }
.iv-target-path { font-family: ui-monospace, monospace; word-break: break-all; }
.iv-target-detect { font-size: 11.5px; margin-top: 2px; }
.iv-contexts { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--line); }
.iv-context-title { display: flex; align-items: center; gap: 8px; font-weight: 600; }
.iv-context-options { display: flex; align-items: center; flex-wrap: wrap; gap: 14px; margin: 10px 0 8px; }
.iv-context-option { display: inline-flex; align-items: center; gap: 5px; cursor: pointer; }
.iv-realms { display: flex; align-items: center; flex-wrap: wrap; gap: 14px; margin-top: 12px; }
.iv-realm-option { display: inline-flex; align-items: center; gap: 5px; cursor: pointer; }
.iv-ok { color: #2e9e5b; }
.iv-muted { color: var(--ink-3); }
.iv-err, .iv-restart { color: var(--err, #c0392b); }
.iv-actions { display: flex; align-items: center; gap: 14px; margin-top: 16px; }
.iv-result { font-size: 12.5px; }
.iv-restart { font-size: 12px; margin-top: 10px; }
</style>
