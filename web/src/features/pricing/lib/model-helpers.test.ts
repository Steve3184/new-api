/* Copyright (C) 2023-2026 QuantumNous */
import { describe, expect, test } from 'vitest'

import {
  getAvailableGroups,
  getDisplayGroupPricing,
  getDisplayGroupRatio,
  getEffectiveGroupRatio,
} from './model-helpers'

const model = {
  id: 1,
  model_name: 'test-model',
  quota_type: 0 as const,
  model_ratio: 1,
  completion_ratio: 1,
  enable_groups: ['default', 'vip'],
  group_ratio: { default: 1, vip: 0.5 },
}

describe('model square display group ratio', () => {
  test('uses the lowest enabled group ratio without a filter', () => {
    expect(getDisplayGroupRatio(model)).toBe(0.5)
  })

  test('uses the selected group ratio when a filter is active', () => {
    expect(getDisplayGroupRatio(model, 'default')).toBe(1)
  })

  test('supports models enabled for every group', () => {
    expect(
      getDisplayGroupRatio(
        {
          ...model,
          enable_groups: ['all'],
          group_ratio: { default: 1, vip: 0.5 },
        },
        undefined
      )
    ).toBe(0.5)
  })

  test('falls back to the base ratio without usable group prices', () => {
    expect(getDisplayGroupRatio({ ...model, group_ratio: {} })).toBe(1)
  })
})

describe('model square group visibility', () => {
  test('includes visible-only groups in model details', () => {
    expect(
      getAvailableGroups(model, { default: { desc: 'Default', ratio: 1 } }, [
        'vip',
      ])
    ).toEqual(['default', 'vip'])
  })
})

describe('model square subscription group pricing', () => {
  const subscriptionModel = {
    ...model,
    enable_groups: ['default', 'go-plan'],
    group_ratio: { default: 1, 'go-plan': 0.6 },
    subscription_groups: ['go-plan'],
  }

  test('excludes subscription groups from the summary price', () => {
    expect(getDisplayGroupPricing(subscriptionModel)).toEqual({
      ratio: 1,
      subscription: false,
    })
  })

  test('falls back to subscription groups when the model has no other group', () => {
    expect(
      getDisplayGroupPricing({
        ...subscriptionModel,
        enable_groups: ['go-plan'],
      })
    ).toEqual({ ratio: 0.6, subscription: true })
  })

  test('marks a selected subscription group as a subscription price', () => {
    expect(getDisplayGroupPricing(subscriptionModel, 'go-plan')).toEqual({
      ratio: 0.6,
      subscription: true,
    })
  })
})

describe('effective group ratio', () => {
  test('multiplies the group ratio by the matched model rule', () => {
    expect(
      getEffectiveGroupRatio(
        { ...model, group_model_ratio: { vip: 0.6 } },
        { default: 1, vip: 1.2 },
        'vip'
      )
    ).toBe(0.72)
  })

  test('keeps the group ratio for groups without a model rule', () => {
    expect(
      getEffectiveGroupRatio(
        { ...model, group_model_ratio: { vip: 0.6 } },
        { default: 0.8, vip: 1.2 },
        'default'
      )
    ).toBe(0.8)
  })
})
