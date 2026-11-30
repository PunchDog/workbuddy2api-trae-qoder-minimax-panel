<template>
  <div class="wb-qprog">
    <div class="wb-qprog-track">
      <div class="wb-qprog-fill" :class="'fill-' + tone" :style="{ width: pct + '%' }" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

/** 队列进度条（现役 qBarFill / 账号池积分条 3px 轨）。 */
const props = withDefaults(defineProps<{
  done: number
  total: number
  tone?: string
}>(), { tone: 'accent' })

const pct = computed<number>(() => {
  if (!props.total) return 0
  return Math.max(0, Math.min(100, Math.round((props.done / props.total) * 100)))
})
</script>

<style scoped>
.wb-qprog-track { height: 3px; background: var(--surface-2); border-radius: 2px; overflow: hidden; }
.wb-qprog-fill { height: 100%; background: var(--accent); transition: width 0.2s; }
.wb-qprog-fill.fill-ok { background: var(--ok); }
.wb-qprog-fill.fill-bad { background: var(--bad); }
</style>
