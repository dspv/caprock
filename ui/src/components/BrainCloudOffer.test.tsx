// DRAFT (2nd Brain Cloud): when the offer may show, and what its button says.
import { describe, expect, it } from 'vitest'
import type { BrainBackupStatus } from '@/lib/api'
import { BRAIN_CLOUD_MIN_MEMORIES, brainCloudPage, brainCloudShown, subscribeLabel } from './BrainCloudOffer'

const off: BrainBackupStatus = { on: false, pending: false, has_key: false, key_where: {}, server: 'caprock.dev', min_gap_hours: 6 }

describe('brainCloudShown', () => {
  it('shows for a brain of real size with no cloud copy', () => {
    expect(brainCloudShown(BRAIN_CLOUD_MIN_MEMORIES, off, true)).toBe(true)
  })
  it('stays quiet for a small brain, a backup already on or waiting, an answer still running, or nothing read yet', () => {
    expect(brainCloudShown(BRAIN_CLOUD_MIN_MEMORIES - 1, off, true)).toBe(false)
    expect(brainCloudShown(5000, { ...off, on: true }, true)).toBe(false)
    expect(brainCloudShown(5000, { ...off, pending: true }, true)).toBe(false)
    expect(brainCloudShown(5000, off, false)).toBe(false)
    expect(brainCloudShown(undefined, off, true)).toBe(false)
    expect(brainCloudShown(5000, undefined, true)).toBe(false)
  })
})

describe('subscribeLabel', () => {
  it('names the charge', () => {
    expect(subscribeLabel('month')).toBe('Subscribe · $4 a month')
    expect(subscribeLabel('year')).toBe('Subscribe · $36 a year')
  })
})

describe('brainCloudPage', () => {
  it('carries the count in the fragment only, never a query', () => {
    expect(brainCloudPage(1284)).toBe('https://caprock.dev/brain-cloud/#memories=1284')
    expect(brainCloudPage(undefined)).toBe('https://caprock.dev/brain-cloud/')
    expect(brainCloudPage(0)).toBe('https://caprock.dev/brain-cloud/')
    expect(brainCloudPage(1.5)).toBe('https://caprock.dev/brain-cloud/')
  })
})
