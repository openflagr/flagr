import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Flag, FlagSnapshot } from '@/api/types'
import * as crudApi from '@/api/crud'
import { ApiHttpError } from '@/api/errors'
import { err, ok, type ApiResult } from '@/api/result'
import {
  createFlag,
  filterFlags,
  getFlagsCache,
  openDeletedFlagHistory,
  refreshFlags,
  restoreFlag,
  setFlagsCache,
  type FlagsListVm,
} from './flagsListPage'

vi.mock('@/api/crud', () => ({
  listFlagsIfStale: vi.fn(),
  createFlag: vi.fn(),
  restoreFlag: vi.fn(),
  listFlagSnapshots: vi.fn(),
}))

type ListResult = Awaited<ReturnType<typeof crudApi.listFlagsIfStale>>

const flagWithId = (id: number) => ({ id, description: `flag ${id}` }) as Flag
const ids = (flags: Flag[] | undefined) => flags?.map((f) => f.id)

/** Queue a list response that the test resolves by hand. */
function deferList(): (result: ListResult) => void {
  const { promise, resolve } = Promise.withResolvers<ListResult>()
  vi.mocked(crudApi.listFlagsIfStale).mockReturnValueOnce(promise)
  return resolve
}

const flush = () => new Promise((done) => setTimeout(done))

function listVm(flags: Flag[] = []): FlagsListVm {
  return {
    $message: Object.assign(vi.fn(), { error: vi.fn(), success: vi.fn(), warning: vi.fn() }),
    $confirm: () => Promise.resolve(),
    flags,
    loaded: false,
    loadFailed: false,
    deletedFlags: [],
    newFlag: { description: 'new' },
  } as unknown as FlagsListVm
}

describe('flag list cache', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    setFlagsCache({ flags: [flagWithId(1)], maxSnapshotID: 10 })
  })

  it('sends the cached snapshot ID and stores the new list with its ID', async () => {
    const respond = deferList()
    const vm = listVm()
    refreshFlags(vm)
    expect(crudApi.listFlagsIfStale).toHaveBeenCalledWith(10)

    respond(ok({ flags: [flagWithId(2), flagWithId(1)], maxSnapshotID: 11 }))
    await flush()
    expect(ids(vm.flags)).toEqual([2, 1])
    expect(getFlagsCache()?.maxSnapshotID).toBe(11)
  })

  it('shows the cached list when it is current but the page is empty after a failed load', async () => {
    const vm = listVm()
    deferList()(err(new ApiHttpError(500, 'boom')))
    refreshFlags(vm)
    await flush()
    expect(vm.loadFailed).toBe(true)

    deferList()(ok(null))
    refreshFlags(vm)
    await flush()
    expect(vm.loadFailed).toBe(false)
    expect(ids(vm.flags)).toEqual([1])
  })

  it('ignores an older refresh that finishes last', async () => {
    const respondOld = deferList()
    const respondNew = deferList()
    const vm = listVm()
    refreshFlags(vm)
    refreshFlags(vm)
    respondNew(ok({ flags: [flagWithId(3), flagWithId(1)], maxSnapshotID: 12 }))
    await flush()
    respondOld(ok({ flags: [flagWithId(1)], maxSnapshotID: 11 }))
    await flush()

    expect(ids(vm.flags)).toEqual([3, 1])
    expect(getFlagsCache()?.maxSnapshotID).toBe(12)
  })

  it.each([
    {
      name: 'created',
      run: (vm: FlagsListVm) => {
        vi.mocked(crudApi.createFlag).mockResolvedValue(ok(flagWithId(2)))
        createFlag(vm)
      },
    },
    {
      name: 'restored',
      run: (vm: FlagsListVm) => {
        vi.mocked(crudApi.restoreFlag).mockResolvedValue(ok(flagWithId(2)))
        restoreFlag(vm, flagWithId(2))
      },
    },
  ])('keeps a $name flag when a refresh was already in flight', async ({ run }) => {
    const respondOld = deferList()
    const respondNew = deferList()
    const vm = listVm(getFlagsCache()?.flags)
    refreshFlags(vm)
    run(vm)
    await flush()
    expect(ids(vm.flags)).toEqual([2, 1])
    expect(ids(getFlagsCache()?.flags)).toEqual([1])

    respondOld(ok({ flags: [flagWithId(1)], maxSnapshotID: 10 }))
    await flush()
    expect(ids(vm.flags)).toEqual([2, 1])

    respondNew(ok({ flags: [flagWithId(2), flagWithId(1)], maxSnapshotID: 11 }))
    await flush()
    expect(ids(vm.flags)).toEqual([2, 1])
    expect(getFlagsCache()?.maxSnapshotID).toBe(11)
  })
})

describe('openDeletedFlagHistory', () => {
  const flagA = flagWithId(1)
  const flagB = flagWithId(2)
  const snapshotsOf = (flag: Flag) => [{ id: 10, flag }] as FlagSnapshot[]

  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('shows the snapshots of a deleted flag without restoring it', async () => {
    vi.mocked(crudApi.listFlagSnapshots).mockResolvedValue(ok(snapshotsOf(flagA)))
    const vm = listVm()
    openDeletedFlagHistory(vm, flagA)
    expect(vm.deletedHistoryVisible).toBe(true)
    expect(vm.deletedHistoryLoaded).toBe(false)
    await flush()
    expect(crudApi.listFlagSnapshots).toHaveBeenCalledWith(flagA.id)
    expect(vm.deletedHistoryLoaded).toBe(true)
    expect(vm.deletedHistorySnapshots).toEqual(snapshotsOf(flagA))
    expect(crudApi.restoreFlag).not.toHaveBeenCalled()
  })

  it('ignores a late response for a previously opened flag', async () => {
    const first = Promise.withResolvers<ApiResult<FlagSnapshot[]>>()
    vi.mocked(crudApi.listFlagSnapshots)
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce(ok(snapshotsOf(flagB)))
    const vm = listVm()
    openDeletedFlagHistory(vm, flagA)
    openDeletedFlagHistory(vm, flagB)
    await flush()
    first.resolve(ok(snapshotsOf(flagA)))
    await flush()
    expect(vm.deletedHistorySnapshots).toEqual(snapshotsOf(flagB))
  })

  it('stays open when an earlier request for the same flag fails after reopening', async () => {
    const first = Promise.withResolvers<ApiResult<FlagSnapshot[]>>()
    vi.mocked(crudApi.listFlagSnapshots)
      .mockReturnValueOnce(first.promise)
      .mockResolvedValueOnce(ok(snapshotsOf(flagA)))
    const vm = listVm()
    openDeletedFlagHistory(vm, flagA)
    vm.deletedHistoryVisible = false
    openDeletedFlagHistory(vm, flagA)
    await flush()
    first.resolve(err(new ApiHttpError(500, 'boom')))
    await flush()
    expect(vm.deletedHistoryVisible).toBe(true)
    expect(vm.deletedHistorySnapshots).toEqual(snapshotsOf(flagA))
  })

  it('closes the dialog and reports an error when loading fails', async () => {
    vi.mocked(crudApi.listFlagSnapshots).mockResolvedValue(err(new ApiHttpError(500, 'boom')))
    const vm = listVm()
    openDeletedFlagHistory(vm, flagA)
    await flush()
    expect(vm.deletedHistoryVisible).toBe(false)
    expect(vm.$message.error).toHaveBeenCalled()
  })
})

describe('filterFlags', () => {
  const flags = [
    { id: 12, key: 'checkout_v2', description: 'New Checkout', tags: [{ value: 'Payments' }] },
    { id: 34, key: 'banner', description: 'Holiday banner', tags: [{ value: 'payments' }] },
    { id: 56 },
  ] as Flag[]

  it.each([
    ['', [12, 34, 56]],
    ['34', [34]],
    ['CHECKOUT_V2', [12]],
    ['holiday', [34]],
    ['payments', [12, 34]],
    ['payments,banner', [34]],
    ['missing', []],
  ])('matches %j by ID, key, description, or tag', (term, expected) => {
    expect(ids(filterFlags(flags, term))).toEqual(expected)
  })
})
