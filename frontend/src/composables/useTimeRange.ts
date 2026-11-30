/** 顶栏时间维度键与选项；面板状态和 API 查询口径分别由 panel store、timeRangeLegacy 管理。 */
export type TimeRangeKey = 'today' | 'yesterday' | 'thisweek' | 'lastweek' | 'thismonth' | 'thisyear'

export interface TimeRangeOption {
  key: TimeRangeKey
  label: string
}

export const TIME_RANGES: TimeRangeOption[] = [
  { key: 'today', label: '今天' },
  { key: 'yesterday', label: '昨天' },
  { key: 'thisweek', label: '本周' },
  { key: 'lastweek', label: '上周' },
  { key: 'thismonth', label: '本月' },
  { key: 'thisyear', label: '今年' },
]
