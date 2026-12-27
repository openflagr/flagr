import { describe, expect, it, vi } from 'vitest'
import * as crudApi from '@/api/crud'
import { ok } from '@/api/result'
import {
  deleteConstraint,
  deleteSegment,
  deleteTag,
  deleteVariant,
  handleCreateTag,
  type FlagPageVm,
} from './flagPage'

vi.mock('@/api/crud', () => ({
  createTag: vi.fn(),
  deleteTag: vi.fn(),
  deleteVariant: vi.fn(),
  deleteSegment: vi.fn(),
  deleteConstraint: vi.fn(),
}))

describe('local updates after deletes and tag creation', () => {
  function editedVm() {
    const segment = { id: 3, description: 's', rolloutPercent: 100, distributions: [], constraints: [
      { id: 4, property: 'p', operator: 'EQ', value: '"v"' },
      { id: 5, property: 'q', operator: 'EQ', value: '"w"' },
    ] }
    return {
      flagId: '42',
      newTag: { value: '' },
      $message: Object.assign(vi.fn(), { error: vi.fn(), success: vi.fn(), warning: vi.fn() }),
      $confirm: () => Promise.resolve(),
      allTags: [{ id: 1, value: 't' }],
      flag: {
        description: 'unsaved edit',
        tags: [{ id: 1, value: 't' }],
        variants: [{ id: 2, key: 'v' }, { id: 6, key: 'unsaved key' }],
        segments: [segment, { ...segment, id: 7, description: 'unsaved segment' }],
      },
    } as unknown as FlagPageVm
  }

  it('removes only the deleted item', async () => {
    for (const api of [crudApi.deleteTag, crudApi.deleteVariant, crudApi.deleteSegment, crudApi.deleteConstraint]) {
      vi.mocked(api).mockResolvedValue(ok(undefined))
    }
    const vm = editedVm()
    const [first, second] = vm.flag.segments!
    deleteTag(vm, vm.flag.tags[0])
    deleteVariant(vm, vm.flag.variants[0])
    deleteConstraint(vm, { segment: second, constraint: second.constraints![0] })
    deleteSegment(vm, first)

    await vi.waitFor(() => expect(vm.$message.success).toHaveBeenCalledTimes(4))
    expect(vm.flag.description).toBe('unsaved edit')
    expect(vm.flag.tags).toEqual([])
    expect(vm.flag.variants).toEqual([{ id: 6, key: 'unsaved key' }])
    expect(vm.flag.segments).toHaveLength(1)
    expect(vm.flag.segments![0]).toMatchObject({ id: 7, description: 'unsaved segment', constraints: [{ id: 5 }] })
    expect(vm.allTags).toEqual([{ id: 1, value: 't' }])
  })

  it('adds a new tag to the flag and the suggestions once', async () => {
    const tag = { id: 8, value: 'new' }
    vi.mocked(crudApi.createTag).mockResolvedValue(ok(tag))
    const vm = editedVm()
    handleCreateTag(vm, { value: 'new' })
    await vi.waitFor(() => expect(vm.flag.tags).toContainEqual(tag))
    expect(vm.allTags).toEqual([{ id: 1, value: 't' }, tag])
  })
})
