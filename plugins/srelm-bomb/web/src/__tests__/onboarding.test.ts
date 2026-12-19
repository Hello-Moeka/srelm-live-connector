import { describe, expect, it } from 'vitest'
import {
  CONTROL_TOUR_STEPS,
  ONBOARDING_STORAGE_KEY,
  hasCompletedOnboarding,
  markOnboardingCompleted,
} from '../components/OnboardingGuide'

describe('onboarding guide', () => {
  it('defines 6 unique, well-formed interactive tour steps', () => {
    expect(CONTROL_TOUR_STEPS).toHaveLength(6)
    const ids = new Set(CONTROL_TOUR_STEPS.map((s) => s.id))
    expect(ids.size).toBe(6)
    for (const step of CONTROL_TOUR_STEPS) {
      expect(step.title.trim().length).toBeGreaterThan(0)
      expect(step.body.trim().length).toBeGreaterThan(0)
    }
    expect(CONTROL_TOUR_STEPS[0].target).toBeUndefined()
  })

  it('handles missing window/localStorage gracefully', () => {
    expect(ONBOARDING_STORAGE_KEY).toBeTruthy()
    expect(() => hasCompletedOnboarding()).not.toThrow()
    expect(() => markOnboardingCompleted()).not.toThrow()
  })
})
