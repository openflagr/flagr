import type { DistributionDraft } from '@/api/types'

/** Mirrors TotalBucketNum, PercentMultiplier and FlagHashSHA256 in pkg/entity. */
const TOTAL_BUCKETS = 1000
const BUCKETS_PER_PERCENT = 10
const HASH_SHA256 = 'sha256'

export type Split = Pick<DistributionDraft, 'variantID' | 'percent'>[]

export interface SplitChange {
  /** Percent of enrolled entities that stay enrolled but get another variant. */
  switching: number
  /** Percent of enrolled entities that are no longer enrolled. */
  leaving: number
}

/** The variant each bucket is assigned, or null for buckets outside the rollout. */
function assignBuckets(split: Split, rolloutPercent: number, hash?: string): (number | null)[] {
  const buckets: (number | null)[] = []
  // Variants own contiguous bucket ranges in variant ID order.
  for (const { variantID, percent } of [...split].sort((a, b) => a.variantID - b.variantID)) {
    const width = percent * BUCKETS_PER_PERCENT
    for (let i = 0; i < width; i++) {
      // sha256 enrolls by a separate bucket. crc32 enrolls the start of each variant's range,
      // so its enrolled buckets depend on the split.
      const enrolled = hash === HASH_SHA256 || 100 * i <= (width - 1) * rolloutPercent
      buckets.push(enrolled ? variantID : null)
    }
  }
  return buckets
}

function isComplete(split: Split): boolean {
  return split.reduce((sum, d) => sum + d.percent, 0) * BUCKETS_PER_PERCENT === TOTAL_BUCKETS
}

/** With a single variant it is a feature flag, not an experiment. */
function hasSeveralVariants(split: Split): boolean {
  return split.filter((d) => d.percent > 0).length > 1
}

/**
 * Estimates what saving a new split does to entities already enrolled in a segment.
 * Returns null when nobody is affected, when either split does not add up to 100%, or when
 * either split has a single variant (starting an experiment, or rolling out its winner).
 */
export function estimateSplitChange(
  before: Split,
  after: Split,
  rolloutPercent: number,
  hash?: string,
): SplitChange | null {
  if (rolloutPercent === 0) return null
  if (![before, after].every((split) => isComplete(split) && hasSeveralVariants(split))) return null

  const next = assignBuckets(after, rolloutPercent, hash)
  let enrolled = 0
  let switching = 0
  let leaving = 0
  assignBuckets(before, rolloutPercent, hash).forEach((variantID, bucket) => {
    if (variantID === null) return
    enrolled++
    if (next[bucket] === null) leaving++
    else if (next[bucket] !== variantID) switching++
  })
  if (switching + leaving === 0) return null
  return { switching: (100 * switching) / enrolled, leaving: (100 * leaving) / enrolled }
}

function formatShare(percent: number): string {
  return percent < 1 ? 'less than 1%' : `about ${Math.round(percent)}%`
}

const SPLIT_CHANGE_ADVICE =
  'In a running experiment, this makes your results unreliable. To test a new split, turn this flag off and duplicate it. Then set the split on the copy and turn it on.'

export interface SplitChangeWarning {
  title: string
  advice: string
}

export function splitChangeWarning({ switching, leaving }: SplitChange): SplitChangeWarning {
  const [share, effect] =
    leaving > 0
      ? [leaving, 'stop getting one, and new entities will replace them.']
      : [switching, 'switch to a different one.']
  let title = `This flag is on. If you save, ${formatShare(share)} of the entities getting a variant in this segment will ${effect}`
  if (leaving > 0 && switching > 0) {
    title += ` Also, ${formatShare(switching)} will switch to a different one.`
  }
  return { title, advice: SPLIT_CHANGE_ADVICE }
}
