import { describe, expect, it } from 'vitest'

import {
  createVideoModelPricesForm,
  serializeVideoModelPrices,
  videoModelPriceFamilyRows
} from '../groupsVideoModelPricing'

describe('video model pricing form', () => {
  it('provides Grok prices and the single Muse billing tier on a new group', () => {
    const form = createVideoModelPricesForm()

    const rows = videoModelPriceFamilyRows(form)
    expect(rows.map(({ key }) => key)).toEqual([
      'grok-imagine-video',
      'grok-imagine-video-1.5',
      'muse-video'
    ])
    expect(rows.find(row => row.key === 'muse-video')?.resolutions.map(tier => tier.key)).toEqual(['480p'])
    expect(serializeVideoModelPrices(form)).toEqual({})
    expect(form['grok-imagine-video']['480p']).toBeNull()
    expect(form['grok-imagine-video-1.5']['1080p']).toBeNull()
  })

  it.each([0, 0.02])('round-trips an explicit Muse rate of %s and supports clearing it', rate => {
    const form = createVideoModelPricesForm()
    form['muse-video']['480p'] = rate
    const saved = serializeVideoModelPrices(form)
    expect(saved).toEqual({ 'muse-video': { '480p': rate } })
    const reopened = createVideoModelPricesForm(saved)
    expect(reopened['muse-video']['480p']).toBe(rate)
    reopened['muse-video']['480p'] = ''
    expect(serializeVideoModelPrices(reopened)).toEqual({})
  })

  it('serializes only finite non-negative prices and preserves future families', () => {
    const form = createVideoModelPricesForm({
      'grok-imagine-video-2': { '1080p': 0.4 }
    })
    form['grok-imagine-video']['480p'] = 0.05
    form['grok-imagine-video']['720p'] = ''
    form['grok-imagine-video-1.5']['1080p'] = -1

    expect(serializeVideoModelPrices(form)).toEqual({
      'grok-imagine-video': { '480p': 0.05 },
      'grok-imagine-video-2': { '1080p': 0.4 }
    })
  })

  it('round-trips unknown model families so editing does not discard them', () => {
    const form = createVideoModelPricesForm({
      'grok-imagine-video-2': { '480p': 0.2 }
    })

    expect(videoModelPriceFamilyRows(form).map(({ key }) => key)).toContain(
      'grok-imagine-video-2'
    )
    expect(serializeVideoModelPrices(form)).toMatchObject({
      'grok-imagine-video-2': { '480p': 0.2 }
    })
  })
})
