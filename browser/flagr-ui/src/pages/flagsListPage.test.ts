import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as crudApi from '@/api/crud'
import { ok, type ApiResult } from '@/api/result'
import type { Flag, FlagSnapshot } from '@/api/types'
import { openDeletedFlagHistory, type FlagsListVm } from './flagsListPage'

vi.mock('@/api/crud', () => ({
  listFlagSnapshots: vi.fn(),
  restoreFlag: vi.fn(),
}))

function minimalVm(): FlagsListVm {
  return {
    deletedHistoryVisible: false,
    deletedHistoryLoaded: false,
    deletedHistoryFlag: null,
    deletedHistorySnapshots: [],
    $message: { error: vi.fn() },
  } as unknown as FlagsListVm
}

const flagA: Flag = { id: 1, description: 'a', variants: [] }
const flagB: Flag = { id: 2, description: 'b', variants: [] }
const snapshotsOf = (flag: Flag): FlagSnapshot[] => [{ id: 10, flag }] as FlagSnapshot[]

async function flush() {
  await new Promise((resolve) => setTimeout(resolve))
}

describe('openDeletedFlagHistory', () => {
  beforeEach(() => vi.clearAllMocks())

  it('shows the snapshots of a deleted flag without restoring it', async () => {
    vi.mocked(crudApi.listFlagSnapshots).mockResolvedValue(ok(snapshotsOf(flagA)))
    const vm = minimalVm()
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
    const vm = minimalVm()
    openDeletedFlagHistory(vm, flagA)
    openDeletedFlagHistory(vm, flagB)
    await flush()
    first.resolve(ok(snapshotsOf(flagA)))
    await flush()
    expect(vm.deletedHistorySnapshots).toEqual(snapshotsOf(flagB))
  })

  it('closes the dialog and reports an error when loading fails', async () => {
    vi.mocked(crudApi.listFlagSnapshots).mockResolvedValue({
      ok: false,
      error: { _tag: 'ApiNetworkError' },
    } as ApiResult<FlagSnapshot[]>)
    const vm = minimalVm()
    openDeletedFlagHistory(vm, flagA)
    await flush()
    expect(vm.deletedHistoryVisible).toBe(false)
    expect(vm.$message.error).toHaveBeenCalled()
  })
})
