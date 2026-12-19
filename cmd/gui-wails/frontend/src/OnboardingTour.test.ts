import { describe, expect, it } from 'vitest'
import {
  BASE_ONBOARDING_STEPS,
  computeBubblePlacement,
  escapeTourTargetSelector,
  findTourTarget,
  pluginOnboardingStorageKey,
} from './OnboardingTour'

describe('onboarding bubble placement', () => {
  it('places bubble on preferred side when space is sufficient', () => {
    const placement = computeBubblePlacement(
      { left: 20, top: 80, width: 200, height: 400 },
      'right',
      380,
      240,
      { width: 1180, height: 780 },
    )
    expect(placement.side).toBe('right')
    expect(placement.left).toBe(236)
    expect(placement.arrowTop).toBeGreaterThanOrEqual(24)
    expect(placement.arrowTop).toBeLessThanOrEqual(216)
  })

  it('falls back to top when bottom space is insufficient', () => {
    const placement = computeBubblePlacement(
      { left: 260, top: 520, width: 600, height: 220 },
      'bottom',
      380,
      240,
      { width: 1180, height: 780 },
    )
    expect(placement.side).toBe('top')
    expect(placement.top).toBeLessThan(520)
    expect(placement.arrowLeft).toBeGreaterThanOrEqual(24)
  })

  it('clamps bubble inside small viewport even for large targets', () => {
    const placement = computeBubblePlacement(
      { left: 10, top: 10, width: 950, height: 630 },
      'bottom',
      380,
      250,
      { width: 980, height: 660 },
    )
    expect(placement.left).toBeGreaterThanOrEqual(14)
    expect(placement.left + 380).toBeLessThanOrEqual(980 - 14)
    expect(placement.top).toBeGreaterThanOrEqual(14)
    expect(placement.top + 250).toBeLessThanOrEqual(660 - 14)
  })
})

describe('base onboarding steps', () => {
  it('defines unique ids covering all 4 main pages', () => {
    const ids = new Set(BASE_ONBOARDING_STEPS.map((step) => step.id))
    const pages = new Set(BASE_ONBOARDING_STEPS.map((step) => step.page))
    expect(ids.size).toBe(BASE_ONBOARDING_STEPS.length)
    expect(BASE_ONBOARDING_STEPS.length).toBe(8)
    expect(pages).toEqual(new Set(['live', 'plugins', 'simulator', 'logs']))
    expect(pluginOnboardingStorageKey('Srelm锁链整蛊')).toBe(
      'srelm-plugin-onboarding-v1:Srelm锁链整蛊',
    )
  })

  it('escapes dangerous selector characters without throwing', () => {
    expect(escapeTourTargetSelector('a"b\\')).toBe('[data-tour-id="a\\"b\\\\"]')
    expect(() => findTourTarget('a"b\\')).not.toThrow()
    expect(findTourTarget('a"b\\')).toBeNull()
  })
})
