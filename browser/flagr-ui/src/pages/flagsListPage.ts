import * as crudApi from '@/api/crud'
import type { Router } from 'vue-router'
import type { CreateFlagPayload, Flag, FlagSnapshot } from '@/api/types'
import { requireFlagId } from '@/api/types'
import {
  confirmAndRunApi,
  runApi,
  runCreateApi,
  type ConfirmVm,
  type CreateVm,
} from '@/helpers/runApi'

/** Flag list, newest first, with the snapshot max ID read before it. Every flag change bumps that ID. */
export interface FlagsCache {
  flags: Flag[]
  maxSnapshotID: number
}

let flagsCache: FlagsCache | null = null

export function getFlagsCache(): FlagsCache | null {
  return flagsCache
}

export function setFlagsCache(cache: FlagsCache): void {
  flagsCache = cache
}

export interface FlagsListVm extends ConfirmVm, CreateVm {
  $router: Router
  flags: Flag[]
  loaded: boolean
  /** Last fetch failed — the empty state shows an error + retry, not "no flags". */
  loadFailed: boolean
  deletedFlagsLoaded: boolean
  deletedFlags: Flag[]
  deletedHistoryVisible: boolean
  deletedHistoryLoaded: boolean
  deletedHistoryFlag: Flag | null
  deletedHistorySnapshots: FlagSnapshot[]
  showCreateModal: boolean
  newFlag: { description: string }
}

/** Only the latest refresh may update the page and the cache. */
let latestRefresh = 0

export function refreshFlags(vm: FlagsListVm): void {
  const refresh = ++latestRefresh
  const cachedId = getFlagsCache()?.maxSnapshotID
  runApi(vm, crudApi.listFlagsIfStale(cachedId), {
    onSuccess: (result) => {
      if (refresh !== latestRefresh) return
      vm.loadFailed = false
      if (result) setFlagsCache(result)
      // No result means the cache is current, but this page may not show it yet.
      vm.flags = result?.flags ?? getFlagsCache()?.flags ?? vm.flags
      vm.loaded = true
    },
    // End the loading state on failure: an explicit error state beats an
    // endless spinner, and a later evalOnlyMode flip can refetch.
    onFailure: () => {
      if (refresh !== latestRefresh) return
      vm.loaded = true
      vm.loadFailed = true
    },
  })
}

/**
 * Show a created or restored flag at once, then refresh. The refresh supersedes one already in
 * flight, whose list may predate the flag. Copies the array because the cache shares it.
 */
function showNewFlag(vm: FlagsListVm, flag: Flag): void {
  vm.flags = [flag, ...vm.flags.filter((el) => el.id !== flag.id)]
  refreshFlags(vm)
}

export function mountFlagsList(vm: FlagsListVm): void {
  refreshFlags(vm)
}

export function createFlag(vm: FlagsListVm, params?: Partial<CreateFlagPayload>): void {
  if (!vm.newFlag.description) return
  const payload: CreateFlagPayload = params
    ? { ...vm.newFlag, ...params }
    : { ...vm.newFlag }
  runCreateApi(vm, () => crudApi.createFlag(payload), {
    successMessage: 'Flag created',
    onSuccess: (flag) => {
      vm.newFlag.description = ''
      vm.showCreateModal = false
      showNewFlag(vm, flag)
    },
  })
}

export function createBooleanFlag(vm: FlagsListVm): void {
  createFlag(vm, { template: 'simple_boolean_flag' })
}

export function restoreFlag(vm: FlagsListVm, row: Flag): void {
  const flagId = requireFlagId(row)
  confirmAndRunApi(
    vm,
    'This will recover the deleted flag. Continue?',
    () => crudApi.restoreFlag(flagId),
    {
      successMessage: 'Flag restored',
      onSuccess: (flag) => {
        vm.deletedFlags = vm.deletedFlags.filter((el) => el.id !== flag.id)
        showNewFlag(vm, flag)
      },
    },
  )
}

export function fetchDeletedFlags(vm: FlagsListVm): void {
  if (vm.deletedFlagsLoaded) return
  runApi(vm, crudApi.listDeletedFlags(), {
    onSuccess: (data) => {
      vm.deletedFlags = [...data].reverse()
      vm.deletedFlagsLoaded = true
    },
  })
}

/** Only the latest opening may update the history dialog, even when the same flag is reopened. */
let latestHistoryOpen = 0

/** Show a deleted flag's history without restoring it. */
export function openDeletedFlagHistory(vm: FlagsListVm, row: Flag): void {
  const open = ++latestHistoryOpen
  const flagId = requireFlagId(row)
  vm.deletedHistoryFlag = row
  vm.deletedHistorySnapshots = []
  vm.deletedHistoryLoaded = false
  vm.deletedHistoryVisible = true
  runApi(vm, crudApi.listFlagSnapshots(flagId), {
    onSuccess: (snapshots) => {
      if (open !== latestHistoryOpen) return
      vm.deletedHistorySnapshots = snapshots
      vm.deletedHistoryLoaded = true
    },
    onFailure: () => {
      if (open !== latestHistoryOpen) return
      vm.deletedHistoryVisible = false
    },
  })
}

export function datetimeFormatter(_row: Flag, _col: unknown, val: string): string {
  return val ? val.split('.')[0] : ''
}

/** Flags matching every comma-separated term by ID, key, description, or tag. */
export function filterFlags(flags: Flag[], searchTerm: string): Flag[] {
  if (!searchTerm) return flags
  const terms = searchTerm.toLowerCase().split(',')
  return flags.filter(({ id, key, description, tags }) =>
    terms.every(
      (t) =>
        id?.toString().includes(t) ||
        key?.toLowerCase().includes(t) ||
        description?.toLowerCase().includes(t) ||
        tags?.some((tag) => tag.value?.toLowerCase().includes(t)),
    ),
  )
}

export function filterStatus(value: boolean, row: Flag): boolean {
  return row.enabled === value
}

export function goToFlag(vm: FlagsListVm, row: Flag): void {
  vm.$router.push({ name: 'flag', params: { flagId: String(row.id) } })
}