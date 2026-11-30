/*
 * stats.ts —— 用量统计时间窗口参数。
 * 与 timeRangeLegacy.trangeQuery 同源，保留给 UsageView 生成统计区间展示。
 */
import { trangeQuery, type TrangeState } from '@/utils/timeRangeLegacy'

export interface StatsRange {
  from?: string
  to?: string
  hours?: number
}

/** 把时间控件状态映射成统计区间参数（from/to 为秒串，hours 为小时数）。 */
export function statsRangeFromState(st: TrangeState, nowMs?: number): StatsRange {
  const q = trangeQuery(st, true, nowMs)
  const out: StatsRange = {}
  const from = q.get('from')
  const to = q.get('to')
  const hours = q.get('hours')
  if (from !== null) out.from = from
  if (to !== null) out.to = to
  if (hours !== null) out.hours = Number(hours)
  return out
}
