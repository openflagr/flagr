import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as crudApi from '@/api/crud'
import type { Flag } from '@/api/types'
import { deleteConstraint, deleteSegment, deleteTag, deleteVariant, type FlagPageVm } from './flagPage'
import { restoreFlag, type FlagsListVm } from './flagsListPage'

vi.mock('@/api/crud', () => {
  const pending = () => vi.fn(() => new Promise(() => {}))
  return {
    deleteTagAndReload: pending(),
    deleteVariant: pending(),
    deleteSegment: pending(),
    deleteConstraint: pending(),
    restoreFlag: pending(),
  }
})

const FLAG_ID = '42'
const SEGMENT = { id: 3, description: '', rolloutPercent: 100, constraints: [], distributions: [] }
const CONSTRAINT = { id: 4, property: 'country', operator: 'EQ', value: '"US"' }

function vmWith($confirm: () => Promise<void>) {
  return {
    flagId: FLAG_ID,
    flag: { description: '', tags: [], variants: [], segments: [] },
    $confirm: vi.fn($confirm),
  } as unknown as FlagPageVm & FlagsListVm
}

const actions = [
  { name: 'deleteTag', run: (vm: FlagPageVm) => deleteTag(vm, { id: 1, value: 't' }), api: crudApi.deleteTagAndReload, args: [FLAG_ID, 1] },
  { name: 'deleteVariant', run: (vm: FlagPageVm) => deleteVariant(vm, { id: 2, key: 'v' }), api: crudApi.deleteVariant, args: [FLAG_ID, 2] },
  { name: 'deleteSegment', run: (vm: FlagPageVm) => deleteSegment(vm, SEGMENT), api: crudApi.deleteSegment, args: [FLAG_ID, 3] },
  { name: 'deleteConstraint', run: (vm: FlagPageVm) => deleteConstraint(vm, { segment: SEGMENT, constraint: CONSTRAINT }), api: crudApi.deleteConstraint, args: [FLAG_ID, 3, 4] },
  { name: 'restoreFlag', run: (vm: FlagsListVm) => restoreFlag(vm, { id: 5 } as Flag), api: crudApi.restoreFlag, args: [5] },
]

describe.each(actions)('$name confirmation', ({ run, api, args }) => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('sends nothing when cancelled', async () => {
    const vm = vmWith(() => Promise.reject(new Error('cancel')))
    run(vm)
    await new Promise((done) => setTimeout(done))
    expect(vm.$confirm).toHaveBeenCalledOnce()
    expect(api).not.toHaveBeenCalled()
  })

  it('sends the request once confirmed', async () => {
    run(vmWith(() => Promise.resolve()))
    await vi.waitFor(() => expect(api).toHaveBeenCalledOnce())
    expect(api).toHaveBeenCalledWith(...args)
  })
})
