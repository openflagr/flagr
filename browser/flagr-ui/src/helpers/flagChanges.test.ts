import { describe, expect, it } from 'vitest'
import { summarizeFlagChanges } from './flagChanges'
import type { Flag, Segment } from '@/api/types'

const segment = (over: Partial<Segment> = {}): Segment => ({
  id: 1,
  description: 'AU users',
  rank: 0,
  rolloutPercent: 10,
  constraints: [{ id: 1, property: 'country', operator: 'EQ', value: '"AU"' }],
  distributions: [
    { id: 1, percent: 50, variantID: 1, variantKey: 'control' },
    { id: 2, percent: 50, variantID: 2, variantKey: 'treatment' },
  ],
  ...over,
})
const everyone = segment({ id: 2, description: 'Everyone', rank: 1, constraints: [], distributions: [] })

const flag = (over: Partial<Flag> = {}): Flag => ({
  id: 1,
  key: 'checkout',
  description: 'New checkout',
  enabled: false,
  dataRecordsEnabled: false,
  updatedAt: '2026-01-01T00:00:00Z',
  tags: [],
  variants: [
    { id: 1, key: 'control', attachment: {} },
    { id: 2, key: 'treatment', attachment: { color: 'red', size: { w: 1, h: 2 } } },
  ],
  segments: [segment(), everyone],
  ...over,
})

const changed = (title: string, ...changes: object[]) => [{ title, status: 'changed', changes }]

describe('summarizeFlagChanges', () => {
  it('ignores timestamps and authorship', () => {
    const after = flag({ updatedAt: '2026-02-02T00:00:00Z', updatedBy: 'someone' })
    expect(summarizeFlagChanges(after, flag())).toEqual([])
  })

  it('treats absent and empty text as the same', () => {
    expect(summarizeFlagChanges(flag({ notes: '' }), flag())).toEqual([])
  })

  it('lists changed flag settings', () => {
    const after = flag({ enabled: true, entityType: 'user' })
    expect(summarizeFlagChanges(after, flag())).toEqual(changed(
      'Flag',
      { label: 'Enabled', before: 'off', after: 'on' },
      { label: 'Entity type', before: '(empty)', after: 'user' },
    ))
  })

  it('shows flag fields it has no label for', () => {
    const after = { ...flag(), futureSetting: 3 }
    expect(summarizeFlagChanges(after, { ...flag(), futureSetting: 2 } as Flag)).toEqual(
      changed('Flag', { label: 'futureSetting', before: '2', after: '3' }),
    )
  })

  it('keeps only the changed lines of multi-line notes', () => {
    const before = flag({ notes: 'one\ntwo\nthree' })
    expect(summarizeFlagChanges(flag({ notes: 'one\n2\nthree' }), before)).toEqual(
      changed('Flag', { label: 'Notes', before: 'two', after: '2' }),
    )
    expect(summarizeFlagChanges(flag({ notes: 'one\ntwo\nthree\nfour' }), before)).toEqual(
      changed('Flag', { label: 'Notes', before: undefined, after: 'four' }),
    )
  })

  it('narrows attachment edits to the changed values', () => {
    const after = flag()
    after.variants[1].attachment = { size: { h: 3, w: 1 }, color: 'red', isNew: true }
    expect(summarizeFlagChanges(after, flag())).toEqual(changed(
      'Variant "treatment"',
      { label: 'Attachment › size › h', before: '2', after: '3' },
      { label: 'Attachment › isNew', before: undefined, after: 'true' },
    ))
  })

  it('reports a renamed, an added and a removed variant', () => {
    const after = flag({ variants: [{ id: 1, key: 'base', attachment: {} }, { id: 3, key: 'extra', attachment: { a: 1 } }] })
    expect(summarizeFlagChanges(after, flag())).toEqual([
      ...changed('Variant "base"', { label: 'Key', before: 'control', after: 'base' }),
      { title: 'Variant "extra"', status: 'added', changes: [{ label: 'Attachment › a', before: undefined, after: '1' }] },
      { title: 'Variant "treatment"', status: 'removed', changes: [] },
    ])
  })

  it('matches distributions by variant, not by their recreated ids', () => {
    const save = (control: number, treatment: number) => flag({
      segments: [segment({
        distributions: [
          { id: 3, percent: control, variantID: 1, variantKey: 'control' },
          { id: 4, percent: treatment, variantID: 2, variantKey: 'treatment' },
        ],
      }), everyone],
    })
    expect(summarizeFlagChanges(save(50, 50), flag())).toEqual([])
    expect(summarizeFlagChanges(save(80, 20), flag())).toEqual(changed(
      'Segment "AU users"',
      { label: 'Distribution › control', before: '50%', after: '80%' },
      { label: 'Distribution › treatment', before: '50%', after: '20%' },
    ))
  })

  it('reports rollout and constraint changes', () => {
    const after = flag({
      segments: [segment({
        rolloutPercent: 0,
        constraints: [
          { id: 1, property: 'country', operator: 'NEQ', value: '"AU"' },
          { id: 2, property: 'age', operator: 'GT', value: '18' },
        ],
      }), everyone],
    })
    expect(summarizeFlagChanges(after, flag())).toEqual(changed(
      'Segment "AU users"',
      { label: 'Rollout', before: '10%', after: '0%' },
      { label: 'Constraint', before: 'country == "AU"', after: 'country != "AU"' },
      { label: 'Constraint', before: undefined, after: 'age > 18' },
    ))
  })

  it('reports a new segment order, but not re-numbered ranks', () => {
    const reranked = flag({ segments: [segment({ rank: 5 }), { ...everyone, rank: 6 }] })
    expect(summarizeFlagChanges(reranked, flag())).toEqual([])
    expect(summarizeFlagChanges(flag({ segments: [everyone, segment()] }), flag())).toEqual(
      changed('Flag', { label: 'Segment order', before: '"AU users", "Everyone"', after: '"Everyone", "AU users"' }),
    )
  })

  it('tells apart segments that share a description', () => {
    const twins = [segment(), { ...everyone, description: 'AU users' }]
    const after = flag({ segments: [twins[0], { ...twins[1], rolloutPercent: 99 }] })
    expect(summarizeFlagChanges(after, flag({ segments: twins }))[0].title).toBe('Segment "AU users" (#2)')
  })

  it('reports added and removed segments and tags', () => {
    const before = flag({ segments: [everyone], tags: [{ id: 1, value: 'web' }] })
    const after = flag({ segments: [segment()], tags: [{ id: 2, value: 'ios' }] })
    const groups = summarizeFlagChanges(after, before)
    expect(groups.map((g) => [g.title, g.status])).toEqual([
      ['Segment "AU users"', 'added'],
      ['Segment "Everyone"', 'removed'],
      ['Tag "ios"', 'added'],
      ['Tag "web"', 'removed'],
    ])
    expect(groups[0].changes).toContainEqual({ label: 'Rollout', after: '10%' })
  })

  it('describes the oldest snapshot as starting settings', () => {
    const groups = summarizeFlagChanges(flag({ variants: [{ id: 1, key: 'on' }], segments: [] }))
    expect(groups.map((g) => [g.title, g.status])).toEqual([
      ['Starting settings', 'initial'],
      ['Variant "on"', 'initial'],
    ])
    expect(groups[0].changes).toContainEqual({ label: 'Key', after: 'checkout' })
  })
})
