import { describe, expect, it } from 'vitest'
import { TIME_RANGES } from './useTimeRange'

describe('顶栏时间维度键', () => {
  it('保留六个导航选项且顺序稳定', () => {
    expect(TIME_RANGES.map((option) => option.key)).toEqual([
      'today', 'yesterday', 'thisweek', 'lastweek', 'thismonth', 'thisyear',
    ])
  })

  it('每个维度键唯一', () => {
    expect(new Set(TIME_RANGES.map((option) => option.key)).size).toBe(TIME_RANGES.length)
  })
})
