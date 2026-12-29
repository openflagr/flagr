import { describe, expect, it } from 'vitest'
import { estimateSplitChange, splitChangeWarning } from './splitChange'

/** Variant IDs are 1, 2, 3… in the order given. */
const split = (...percents: number[]) =>
  percents.map((percent, i) => ({ variantID: i + 1, percent }))

describe('estimateSplitChange', () => {
  // Shares checked against DistributionArray.Rollout in pkg/entity/distribution.go.
  it.each([
    { before: [50, 50], after: [60, 40], switching: 10 },
    { before: [50, 50], after: [90, 10], switching: 40 },
    { before: [50, 50], after: [34, 33, 33], switching: 49 },
  ])('sha256 $before to $after moves $switching% at any rollout', ({ before, after, switching }) => {
    for (const rollout of [1, 20, 100]) {
      expect(estimateSplitChange(split(...before), split(...after), rollout, 'sha256')).toEqual({
        switching,
        leaving: 0,
      })
    }
  })

  it.each([
    { before: [50, 50], after: [60, 40], rollout: 100, switching: 10, leaving: 0 },
    { before: [50, 50], after: [60, 40], rollout: 20, switching: 0, leaving: 50 },
    { before: [50, 50], after: [90, 10], rollout: 20, switching: 0, leaving: 50 },
    { before: [50, 50], after: [34, 33, 33], rollout: 20, switching: 0, leaving: 66 },
    { before: [50, 50], after: [34, 33, 33], rollout: 50, switching: 16, leaving: 49 },
  ])(
    'crc32 $before to $after at $rollout% rollout',
    ({ before, after, rollout, switching, leaving }) => {
      expect(estimateSplitChange(split(...before), split(...after), rollout, 'crc32')).toEqual({
        switching,
        leaving,
      })
    },
  )

  it('treats a flag without a hash as crc32', () => {
    expect(estimateSplitChange(split(50, 50), split(60, 40), 20)).toEqual(
      estimateSplitChange(split(50, 50), split(60, 40), 20, 'crc32'),
    )
  })

  it('orders variants by ID, not by the order they were selected in', () => {
    const reversed = split(50, 50).reverse()
    expect(estimateSplitChange(split(50, 50), reversed, 100, 'sha256')).toBeNull()
  })

  it('returns null when nobody is affected', () => {
    expect(estimateSplitChange(split(50, 50), split(50, 50), 100, 'sha256')).toBeNull()
    expect(estimateSplitChange(split(50, 50), split(50, 50, 0), 100, 'sha256')).toBeNull()
    expect(estimateSplitChange([], split(50, 50), 100, 'sha256')).toBeNull()
    expect(estimateSplitChange(split(50, 50), split(60, 40), 0, 'sha256')).toBeNull()
  })

  it('returns null while the new split does not add up to 100%', () => {
    expect(estimateSplitChange(split(50, 50), split(60, 50), 100, 'sha256')).toBeNull()
  })
})

describe('splitChangeWarning', () => {
  it('says how many entities change variant', () => {
    const { title, advice } = splitChangeWarning({ switching: 10, leaving: 0 })
    expect(title).toBe(
      'This flag is on. Saving will move about 10% of enrolled entities in this segment to a different variant.',
    )
    expect(advice).toContain('this mixes variants in your results')
  })

  it('says how many entities leave the rollout', () => {
    const { title, advice } = splitChangeWarning({ switching: 0.4, leaving: 50 })
    expect(title).toBe(
      'This flag is on. Saving will remove about 50% of enrolled entities in this segment from the rollout, and others will take their place. It will also move less than 1% to a different variant.',
    )
    expect(advice).toContain('this changes who is being tested')
  })
})
