import { diffArrays } from 'diff'
import { findOperatorUi } from '@/helpers/constraintOperators'
import type { Constraint, Flag, Segment, Tag, Variant } from '@/api/types'

/** One changed setting. `before` is absent when it was added, `after` when it was removed. */
export interface FieldChange {
  label: string
  before?: string
  after?: string
}

/** `initial` marks the oldest snapshot, which has nothing to compare against. */
export type FlagChangeStatus = 'initial' | 'added' | 'removed' | 'changed'

/** Changes to one part of a flag: the flag itself, a variant, a segment or a tag. */
export interface FlagChangeGroup {
  title: string
  status: FlagChangeStatus
  changes: FieldChange[]
}

type Fields = Record<string, unknown>

const EMPTY_TEXT = '(empty)'
const PATH_SEPARATOR = ' › '

/** Bookkeeping that is not a setting, plus nested parts that are summarized separately. */
const FLAG_SKIPPED = ['id', 'createdBy', 'updatedBy', 'updatedAt', 'tags', 'variants', 'segments']
const VARIANT_SKIPPED = ['id', 'key', 'attachment']
const SEGMENT_SKIPPED = ['id', 'rank', 'constraints', 'distributions']

/** Fields without a label fall back to their API name, so new ones are never hidden. */
const FIELD_LABELS: Record<string, string> = {
  key: 'Key',
  description: 'Description',
  enabled: 'Enabled',
  dataRecordsEnabled: 'Data records',
  entityType: 'Entity type',
  hash: 'Hash',
  notes: 'Notes',
  rolloutPercent: 'Rollout',
}

/** The API omits empty strings, so absent, null and '' all mean "not set". */
function isUnset(value: unknown): boolean {
  return value === undefined || value === null || value === ''
}

function isPlainObject(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function formatField(name: string, value: unknown): string {
  if (isUnset(value)) return EMPTY_TEXT
  if (typeof value === 'boolean') return value ? 'on' : 'off'
  if (name === 'rolloutPercent') return `${value}%`
  return typeof value === 'string' ? value : JSON.stringify(value)
}

/** Keep only the lines that differ, so a small edit to long notes stays small. */
function multilineChange(label: string, before: string, after: string): FieldChange {
  const parts = diffArrays(before.split('\n'), after.split('\n'))
  const removed = parts.filter((p) => p.removed).flatMap((p) => p.value)
  const added = parts.filter((p) => p.added).flatMap((p) => p.value)
  return {
    label,
    before: removed.length ? removed.join('\n') || EMPTY_TEXT : undefined,
    after: added.length ? added.join('\n') || EMPTY_TEXT : undefined,
  }
}

function fieldChanges(before: Fields, after: Fields, skipped: string[]): FieldChange[] {
  const names = new Set([...Object.keys(before), ...Object.keys(after)])
  const changes: FieldChange[] = []
  for (const name of names) {
    if (skipped.includes(name)) continue
    const o = before[name]
    const n = after[name]
    if ((isUnset(o) && isUnset(n)) || JSON.stringify(o) === JSON.stringify(n)) continue
    const label = FIELD_LABELS[name] ?? name
    if (typeof o === 'string' && typeof n === 'string' && o && n && `${o}${n}`.includes('\n')) {
      changes.push(multilineChange(label, o, n))
    } else {
      changes.push({ label, before: formatField(name, o), after: formatField(name, n) })
    }
  }
  return changes
}

/** Descend into objects and equal-length lists so only the changed values are listed. */
function jsonChanges(label: string, before: unknown, after: unknown): FieldChange[] {
  if (isPlainObject(before) && isPlainObject(after)) {
    const keys = [...new Set([...Object.keys(before), ...Object.keys(after)])]
    return keys.flatMap((key) => jsonChanges(`${label}${PATH_SEPARATOR}${key}`, before[key], after[key]))
  }
  if (Array.isArray(before) && Array.isArray(after) && before.length === after.length) {
    return before.flatMap((item, i) => jsonChanges(`${label}${PATH_SEPARATOR}${i + 1}`, item, after[i]))
  }
  const o = JSON.stringify(before)
  const n = JSON.stringify(after)
  return o === n ? [] : [{ label, before: o, after: n }]
}

interface Pair<T> {
  before?: T
  after?: T
}

/** Match items across two snapshots: current items in order, then removed ones. */
function pairBy<T>(before: T[], after: T[], keyOf: (item: T) => unknown): Pair<T>[] {
  const old = new Map(before.map((item) => [keyOf(item), item]))
  const current = new Set(after.map(keyOf))
  return [
    ...after.map((item) => ({ before: old.get(keyOf(item)), after: item })),
    ...before.filter((item) => !current.has(keyOf(item))).map((item) => ({ before: item })),
  ]
}

function pairStatus(pair: Pair<unknown>): FlagChangeStatus {
  if (pair.before === undefined) return 'added'
  return pair.after === undefined ? 'removed' : 'changed'
}

function variantGroup(pair: Pair<Variant>): FlagChangeGroup {
  const { before, after } = pair
  const status = pairStatus(pair)
  const title = `Variant "${(after ?? before)?.key}"`
  if (!after) return { title, status, changes: [] }
  const changes = [
    ...fieldChanges({ ...before }, { ...after }, VARIANT_SKIPPED),
    ...jsonChanges('Attachment', before?.attachment ?? {}, after.attachment ?? {}),
  ]
  if (before && before.key !== after.key) {
    changes.unshift({ label: FIELD_LABELS.key, before: before.key, after: after.key })
  }
  return { title, status, changes }
}

function constraintText(c: Constraint | undefined): string | undefined {
  return c && `${c.property} ${findOperatorUi(c.operator)?.exprToken ?? c.operator} ${c.value}`
}

function segmentName(segment: Segment, flag: Flag): string {
  const name = segment.description
  if (!name) return `#${segment.id}`
  const isShared = (flag.segments ?? []).some((s) => s.id !== segment.id && s.description === name)
  return isShared ? `"${name}" (#${segment.id})` : `"${name}"`
}

function segmentGroup(pair: Pair<Segment>, name: string): FlagChangeGroup {
  const { before, after } = pair
  const status = pairStatus(pair)
  const title = `Segment ${name}`
  if (!after) return { title, status, changes: [] }

  // A new segment's title already is its description.
  const skipped = before ? SEGMENT_SKIPPED : [...SEGMENT_SKIPPED, 'description']
  const changes = fieldChanges({ ...before }, { ...after }, skipped)
  if (!before) {
    // "(empty)" is only useful as the other half of a change.
    changes.forEach((change) => delete change.before)
  }
  for (const c of pairBy(before?.constraints ?? [], after.constraints ?? [], (c) => c.id)) {
    const o = constraintText(c.before)
    const n = constraintText(c.after)
    if (o !== n) changes.push({ label: 'Constraint', before: o, after: n })
  }
  // Saving a distribution recreates its rows with new ids, so match on the variant.
  for (const d of pairBy(before?.distributions ?? [], after.distributions ?? [], (d) => d.variantID)) {
    if (d.before?.percent === d.after?.percent) continue
    changes.push({
      label: `Distribution${PATH_SEPARATOR}${(d.after ?? d.before)?.variantKey}`,
      before: d.before && `${d.before.percent}%`,
      after: d.after && `${d.after.percent}%`,
    })
  }
  return { title, status, changes }
}

/** Segments are evaluated in order, so a new order is a real change. */
function segmentOrderChange(before: Flag, after: Flag): FieldChange[] {
  const old = before.segments ?? []
  const current = after.segments ?? []
  const oldIds = old.map((s) => s.id)
  const kept = current.filter((s) => oldIds.includes(s.id))
  const keptBefore = oldIds.flatMap((id) => kept.filter((s) => s.id === id))
  if (kept.every((s, i) => s.id === keptBefore[i].id)) return []
  const names = (segments: Segment[]) => segments.map((s) => segmentName(s, after)).join(', ')
  return [{ label: 'Segment order', before: names(keptBefore), after: names(kept) }]
}

function tagGroup(pair: Pair<Tag>): FlagChangeGroup {
  return { title: `Tag "${(pair.after ?? pair.before)?.value}"`, status: pairStatus(pair), changes: [] }
}

/** Describe one snapshot on its own, for the oldest entry in the history. */
function initialSettings(flag: Flag): FlagChangeGroup[] {
  const blank: Flag = { description: '', variants: [] }
  const groups = partGroups(blank, flag).map((g) => ({ ...g, status: 'initial' as const }))
  const changes = fieldChanges({}, { ...flag }, FLAG_SKIPPED).map(({ label, after }) => ({ label, after }))
  return [{ title: 'Starting settings', status: 'initial', changes }, ...groups]
}

function partGroups(before: Flag, after: Flag): FlagChangeGroup[] {
  return [
    ...pairBy(before.variants ?? [], after.variants ?? [], (v) => v.id).map(variantGroup),
    ...pairBy(before.segments ?? [], after.segments ?? [], (s) => s.id).map((pair) =>
      segmentGroup(pair, pair.after ? segmentName(pair.after, after) : segmentName(pair.before!, before)),
    ),
    ...pairBy(before.tags ?? [], after.tags ?? [], (t) => t.value).map(tagGroup),
  ].filter((g) => g.status !== 'changed' || g.changes.length > 0)
}

/**
 * List the settings that differ between two snapshots of a flag, leaving out
 * ids and timestamps. Pass no `before` for the oldest snapshot.
 */
export function summarizeFlagChanges(after: Flag, before?: Flag): FlagChangeGroup[] {
  if (!before) return initialSettings(after)
  const changes = [
    ...fieldChanges({ ...before }, { ...after }, FLAG_SKIPPED),
    ...segmentOrderChange(before, after),
  ]
  const groups = partGroups(before, after)
  return changes.length ? [{ title: 'Flag', status: 'changed', changes }, ...groups] : groups
}
