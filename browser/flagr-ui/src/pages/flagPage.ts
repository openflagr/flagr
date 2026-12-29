import { nextTick } from 'vue'
import type { Router } from 'vue-router'
import * as evalApi from '@/api/eval'
import * as crudApi from '@/api/crud'
import { variantUsedInDistribution, normalizeFlag, normalizeSegment } from '@/helpers/flagModel'
import { evalSummaryFromResult } from '@/helpers/evaluation'
import type { EntityTypeOption } from '@/helpers/flagModel'
import type {
  BatchEvalContext,
  BatchEvalResult,
  Constraint,
  ConstraintFieldKey,
  Distribution,
  DistributionDraft,
  EvalContext,
  EvalResult,
  EvalSummary,
  FlagSnapshot,
  FlagView,
  PutVariantBody,
  Segment,
  SegmentFieldKey,
  Tag,
  Variant,
} from '@/api/types'
import {
  pluckSegmentIds,
  requireConstraintId,
  requireSegmentId,
  requireTagId,
  requireVariantId,
  isIdentifiedSegment,
} from '@/api/types'
import {
  confirmAndRunApi,
  runApi,
  runCreateApi,
  type ConfirmVm,
  type CreateVm,
} from '@/helpers/runApi'
import { evalOnlyMode } from '@/helpers/serverMode'
import { materializeConstraintForApi } from '@/helpers/constraintOperatorSugar'
import { SNAPSHOT_HIGHLIGHT_MS } from '@/helpers/copyText'
import {
  FLAG_TAB_CONFIG,
  FLAG_TAB_HISTORY,
  parseFlagDeepLink,
  snapshotElementId,
  type FlagTabName,
} from '@/helpers/shareLinks'

export const SNAPSHOT_NOT_FOUND_MESSAGE = 'Snapshot not found on this flag'

export interface FlagPageVm extends ConfirmVm, CreateVm {
  $router: Router
  flagId: string
  flag: FlagView
  newSegment: { description: string; rolloutPercent: number }
  newTag: { value: string }
  tagInputVisible: boolean
  allTags: Tag[]
  entityTypes: EntityTypeOption[]
  allowCreateEntityType: boolean
  dialogCreateSegmentOpen: boolean
  dialogDeleteFlagVisible: boolean
  dialogDuplicateFlagVisible: boolean
  dialogEditDistributionOpen: boolean
  selectedSegment: Segment | null
  distributionDraft: Record<string, DistributionDraft>
  loaded: boolean
  /** Active el-tabs name: config | history. */
  activeTab: FlagTabName
  historyLoaded: boolean
  historyKey: number
  flagSnapshots: FlagSnapshot[]
  /** Snapshot id to scroll to after History finishes loading. */
  pendingSnapshotScrollId: number | null
  evalContext: EvalContext
  evalResult: EvalResult
  evalSummary: EvalSummary | null
  batchEvalContext: BatchEvalContext
  batchEvalResult: BatchEvalResult
  duplicateInFlight?: boolean
}

export const DEFAULT_SEGMENT = { description: '', rolloutPercent: 50 }
export const DEFAULT_TAG = { value: '' }

export const DUPLICATE_FLAG_CONFIRM_MESSAGE =
  'Duplicate this feature flag? A new flag will be created with the same segments, variants, constraints, distributions, and tags.'

/** Element Plus message duration (ms); user can still dismiss early via showClose. */
export const DUPLICATE_SUCCESS_TOAST_DURATION_MS = 10_000

function showDuplicateSuccessToast(vm: FlagPageVm, cloneId: number): void {
  const clonePath = `#/flags/${cloneId}`
  vm.$message({
    type: 'success',
    duration: DUPLICATE_SUCCESS_TOAST_DURATION_MS,
    showClose: true,
    dangerouslyUseHTMLString: true,
    message:
      `Flag cloned successfully. New flag ID: <strong>${cloneId}</strong>. ` +
      `<a href="${clonePath}" class="duplicate-flag-toast-link" aria-label="Open cloned flag ${cloneId}">Open ${clonePath}</a> to update details.`,
  })
}


/** Deletes remove the item locally: reloading the flag would discard other unsaved edits. */
function withoutId<T extends { id?: number }>(items: T[] | undefined, id: number): T[] {
  return (items ?? []).filter((item) => item.id !== id)
}

export function deleteFlag(vm: FlagPageVm): void {
  const id = vm.flagId
  runApi(vm, crudApi.deleteFlag(id), {
    successMessage: `You deleted flag ${id}`,
    onSuccess: () => {
      vm.$router.replace({ name: 'home' })
    },
  })
}

export function duplicateFlag(vm: FlagPageVm): void {
  if (vm.duplicateInFlight) return
  vm.duplicateInFlight = true
  runApi(vm, crudApi.duplicateFlag(vm.flagId), {
    onFailure: () => {
      vm.duplicateInFlight = false
    },
    onSuccess: (cloned) => {
      vm.duplicateInFlight = false
      const cloneId = cloned.id
      if (cloneId == null) {
        vm.$message.error('Duplicate succeeded but response had no flag id')
        return
      }
      vm.dialogDuplicateFlagVisible = false
      showDuplicateSuccessToast(vm, cloneId)
    },
  })
}

export function putFlag(vm: FlagPageVm, onFailure?: () => void): void {
  const f = vm.flag
  runApi(
    vm,
    crudApi.updateFlag(vm.flagId, {
      description: f.description,
      dataRecordsEnabled: f.dataRecordsEnabled,
      key: f.key || '',
      entityType: f.entityType || '',
      notes: f.notes || '',
    }),
    {
      successMessage: 'Flag updated',
      onSuccess: () => syncEvalContextFromFlag(vm),
      onFailure,
    },
  )
}

export function handleToggleEnabled(vm: FlagPageVm, checked: boolean): void {
  runApi(vm, crudApi.setFlagEnabled(vm.flagId, checked), {
    successMessage: `You turned ${checked ? 'on' : 'off'} this feature flag`,
    onSuccess: () => {
      vm.flag.enabled = checked
    },
  })
}

export function handleUpdateFlag(vm: FlagPageVm, patch: Partial<FlagView>): void {
  Object.assign(vm.flag, patch)
}

export function handleCreateTag(
  vm: FlagPageVm,
  { value }: { value: string },
  onCreated?: () => void,
): void {
  vm.newTag.value = value
  runCreateApi(vm, () => crudApi.createTag(vm.flagId, value), {
    successMessage: 'new tag created',
    onSuccess: (tag) => {
      vm.newTag = { ...DEFAULT_TAG }
      for (const tags of [vm.flag.tags, vm.allTags]) {
        if (!tags.some((t) => t.value === tag.value)) tags.push(tag)
      }
      vm.tagInputVisible = false
      onCreated?.()
    },
  })
}

export function handleCancelCreateTag(vm: FlagPageVm): void {
  vm.newTag = { ...DEFAULT_TAG }
  vm.tagInputVisible = false
}

export function handleShowTagInput(vm: FlagPageVm): void {
  vm.tagInputVisible = true
}

export function deleteTag(vm: FlagPageVm, tag: Tag): void {
  const { flagId } = vm
  const tagId = requireTagId(tag)
  confirmAndRunApi(
    vm,
    `Are you sure you want to delete tag #${tag.value}`,
    () => crudApi.deleteTag(flagId, tagId),
    {
      successMessage: 'tag deleted',
      onSuccess: () => {
        vm.flag.tags = withoutId(vm.flag.tags, tagId)
      },
    },
  )
}

export function handleCreateVariant(
  vm: FlagPageVm,
  { key }: { key: string },
  onCreated?: () => void,
): void {
  runCreateApi(vm, () => crudApi.createVariant(vm.flagId, key), {
    successMessage: 'new variant created',
    onSuccess: (variant) => {
      vm.flag.variants = [...vm.flag.variants, variant]
      onCreated?.()
    },
  })
}

export function handleUpdateVariantKey(
  _vm: FlagPageVm,
  { variant, key }: { variant: Variant; key: string },
): void {
  variant.key = key
}

export function handleVariantAttachmentChange(
  _vm: FlagPageVm,
  { variant, valid }: { variant: Variant; valid: boolean },
): void {
  variant.attachmentValid = valid
}

export function putVariant(vm: FlagPageVm, variant: Variant, onFailure?: () => void): void {
  if (variant.attachmentValid === false) {
    vm.$message.error('variant attachment is not valid')
    onFailure?.()
    return
  }
  let attachment: PutVariantBody['attachment']
  const raw = variant.attachment
  if (raw === undefined) {
    attachment = undefined
  } else if (typeof raw === 'string') {
    attachment = undefined
  } else {
    attachment = raw
  }
  runApi(
    vm,
    crudApi.updateVariant(vm.flagId, requireVariantId(variant), {
      key: variant.key,
      attachment,
    }),
    { successMessage: 'variant updated', onFailure },
  )
}

export function deleteVariant(vm: FlagPageVm, variant: Variant): void {
  const { flagId } = vm
  const variantId = requireVariantId(variant)
  if (variantUsedInDistribution(vm.flag, variantId)) {
    vm.$message.warning(
      'This variant is being used by a segment distribution. Please remove the segment or edit the distribution in order to remove this variant.',
    )
    return
  }
  confirmAndRunApi(
    vm,
    `Are you sure you want to delete variant #${variant.id} [${variant.key}]`,
    () => crudApi.deleteVariant(flagId, variantId),
    {
      successMessage: 'variant deleted',
      onSuccess: () => {
        vm.flag.variants = withoutId(vm.flag.variants, variantId)
      },
    },
  )
}

export function createSegment(vm: FlagPageVm): void {
  runCreateApi(vm, () => crudApi.createSegment(vm.flagId, vm.newSegment), {
    successMessage: 'new segment created',
    onSuccess: (segment) => {
      const normalized = normalizeSegment(segment)
      vm.newSegment = { ...DEFAULT_SEGMENT }
      vm.flag.segments = [...(vm.flag.segments ?? []), normalized]
      vm.dialogCreateSegmentOpen = false
    },
  })
}

export function putSegment(vm: FlagPageVm, segment: Segment, onFailure?: () => void): void {
  const rolloutPercent = parseInt(String(segment.rolloutPercent), 10)
  runApi(
    vm,
    crudApi.updateSegment(vm.flagId, requireSegmentId(segment), {
      description: segment.description,
      rolloutPercent,
    }),
    {
      successMessage: 'segment updated',
      onSuccess: () => {
        segment.savedRolloutPercent = rolloutPercent
      },
      onFailure,
    },
  )
}

export function deleteSegment(vm: FlagPageVm, segment: Segment): void {
  const { flagId } = vm
  const segmentId = requireSegmentId(segment)
  confirmAndRunApi(
    vm,
    'Are you sure you want to delete this segment?',
    () => crudApi.deleteSegment(flagId, segmentId),
    {
      successMessage: 'segment deleted',
      onSuccess: () => {
        vm.flag.segments = withoutId(vm.flag.segments, segmentId)
      },
    },
  )
}

export function handleReorderSegments(
  vm: FlagPageVm,
  segments: Segment[],
  onFailure?: () => void,
): void {
  runApi(vm, crudApi.reorderSegments(vm.flagId, pluckSegmentIds(segments)), {
    successMessage: 'segment reordered',
    onFailure,
  })
}

export function moveSegmentUp(vm: FlagPageVm, _element: Segment, index: number): void {
  if (index <= 0) return
  const arr = [...(vm.flag.segments ?? [])]
  ;[arr[index - 1], arr[index]] = [arr[index], arr[index - 1]]
  vm.flag.segments = arr
}

export function moveSegmentDown(vm: FlagPageVm, _element: Segment, index: number): void {
  if (index >= (vm.flag.segments ?? []).length - 1) return
  const arr = [...(vm.flag.segments ?? [])]
  ;[arr[index + 1], arr[index]] = [arr[index], arr[index + 1]]
  vm.flag.segments = arr
}

export function handleUpdateSegmentField(
  _vm: FlagPageVm,
  {
    segment,
    field,
    value,
  }: {
    segment: Segment
    field: SegmentFieldKey
    value: string | number
  },
): void {
  if (field === 'description' && typeof value === 'string') segment.description = value
  else if (field === 'rolloutPercent') segment.rolloutPercent = Number(value)
}

export function createConstraint(
  vm: FlagPageVm,
  { segment, constraint }: { segment: Segment; constraint: Constraint },
  onCreated?: () => void,
): void {
  const c = materializeConstraintForApi({
    ...constraint,
    property: constraint.property.trim(),
    value: constraint.value.trim(),
  })
  runCreateApi(vm, () => crudApi.createConstraint(vm.flagId, requireSegmentId(segment), c), {
    successMessage: 'new constraint created',
    onSuccess: (created) => {
      segment.constraints = [...(segment.constraints ?? []), created]
      onCreated?.()
    },
  })
}

export function putConstraint(
  vm: FlagPageVm,
  { segment, constraint }: { segment: Segment; constraint: Constraint },
  onFailure?: () => void,
): void {
  const prepared = materializeConstraintForApi({
    ...constraint,
    property: constraint.property.trim(),
    value: constraint.value.trim(),
  })
  constraint.property = prepared.property
  constraint.operator = prepared.operator
  constraint.value = prepared.value
  runApi(
    vm,
    crudApi.updateConstraint(
      vm.flagId,
      requireSegmentId(segment),
      requireConstraintId(constraint),
      constraint,
    ),
    { successMessage: 'constraint updated', onFailure },
  )
}

export function deleteConstraint(
  vm: FlagPageVm,
  { segment, constraint }: { segment: Segment; constraint: Constraint },
): void {
  const { flagId } = vm
  const segmentId = requireSegmentId(segment)
  const constraintId = requireConstraintId(constraint)
  confirmAndRunApi(
    vm,
    'Are you sure you want to delete this constraint?',
    () => crudApi.deleteConstraint(flagId, segmentId, constraintId),
    {
      successMessage: 'constraint deleted',
      onSuccess: () => {
        segment.constraints = withoutId(segment.constraints, constraintId)
      },
    },
  )
}

export function handleUpdateConstraintField(
  _vm: FlagPageVm,
  {
    constraint,
    field,
    value,
  }: {
    constraint: Constraint
    field: ConstraintFieldKey
    value: string
  },
): void {
  if (field === 'property') constraint.property = value
  else if (field === 'operator') constraint.operator = value
  else if (field === 'value') constraint.value = value
}

export function handleEditDistribution(vm: FlagPageVm, segment: Segment): void {
  vm.selectedSegment = segment
  const draft: Record<string, DistributionDraft> = {}
  for (const d of segment.distributions ?? []) {
    const { id: _id, ...rest } = d
    draft[d.variantID] = { ...rest }
  }
  vm.distributionDraft = draft
  vm.dialogEditDistributionOpen = true
}

export function handleSaveDistribution(
  vm: FlagPageVm,
  draft: Record<string, DistributionDraft>,
  onFailure?: () => void,
): void {
  const distributions: Distribution[] = Object.values(draft)
    .filter((d) => d.percent !== 0)
    .map((d) => ({ percent: d.percent, variantID: d.variantID, variantKey: d.variantKey }))
  const segment = vm.selectedSegment
  if (!isIdentifiedSegment(segment)) return
  // Each opening of the dialog gets a new draft, so a late response must not touch a later opening.
  const openedDraft = vm.distributionDraft
  const isSameOpening = () => vm.distributionDraft === openedDraft
  runApi(vm, crudApi.putSegmentDistributions(vm.flagId, segment.id, distributions), {
    successMessage: 'distributions updated',
    onSuccess: (data) => {
      segment.distributions = data
      if (isSameOpening()) vm.dialogEditDistributionOpen = false
    },
    onFailure: () => {
      if (isSameOpening()) onFailure?.()
    },
  })
}

export function handleHistoryTabClick(vm: FlagPageVm, tab: { props?: { name?: string } }): void {
  if (tab.props?.name === FLAG_TAB_HISTORY) {
    openHistoryTab(vm)
  }
}

/** Load (or reload) flag snapshots for the History tab. */
export function openHistoryTab(vm: FlagPageVm): void {
  vm.activeTab = FLAG_TAB_HISTORY
  vm.historyLoaded = true
  vm.historyKey++
  loadFlagSnapshots(vm)
}

export function loadFlagSnapshots(vm: FlagPageVm): void {
  runApi(vm, crudApi.listFlagSnapshots(vm.flagId), {
    onSuccess: (data) => {
      vm.flagSnapshots = data
      const pending = vm.pendingSnapshotScrollId
      if (pending == null) return
      vm.pendingSnapshotScrollId = null
      void scrollToSnapshotWhenReady(vm, pending)
    },
  })
}

/** Wait for FlagHistory cards to mount, then scroll/highlight (with one short retry). */
async function scrollToSnapshotWhenReady(vm: FlagPageVm, snapshotId: number): Promise<void> {
  await nextTick()
  if (scrollToSnapshot(snapshotId)) return
  await new Promise<void>((resolve) => {
    requestAnimationFrame(() => resolve())
  })
  if (scrollToSnapshot(snapshotId)) return
  vm.$message.warning(SNAPSHOT_NOT_FOUND_MESSAGE)
}

/**
 * Apply deep-link query (`tab`, `snapshot`) after the flag page is ready.
 * Safe to call on every query change while loaded.
 */
export function applyDeepLink(
  vm: FlagPageVm,
  query: Record<string, unknown> | undefined | null,
): void {
  const link = parseFlagDeepLink(query)
  // Read-only (eval-only) mode has no History tab — change history lives in
  // Git — so a history deep link lands on Config instead of an empty pane.
  if (link.tab === FLAG_TAB_HISTORY && !evalOnlyMode.value) {
    if (link.snapshotId != null) {
      vm.pendingSnapshotScrollId = link.snapshotId
    }
    // Always (re)open history so a fresh paste reloads + scrolls.
    openHistoryTab(vm)
    return
  }
  vm.activeTab = FLAG_TAB_CONFIG
  vm.pendingSnapshotScrollId = null
}

/** Scroll to a snapshot card, open its full diff, and apply a one-shot highlight. Returns whether the node existed. */
export function scrollToSnapshot(snapshotId: number): boolean {
  if (typeof document === 'undefined') return false
  const el = document.getElementById(snapshotElementId(snapshotId))
  if (!el) return false

  const reduceMotion =
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches

  el.scrollIntoView({
    block: 'center',
    behavior: reduceMotion ? 'auto' : 'smooth',
  })
  // After scrolling, so the card is centered on its summary rather than on the long diff.
  el.querySelector('details')?.setAttribute('open', '')
  el.classList.add('snapshot-container--highlight')
  window.setTimeout(() => {
    el.classList.remove('snapshot-container--highlight')
  }, SNAPSHOT_HIGHLIGHT_MS)
  return true
}

export function postEvaluation(vm: FlagPageVm, evalContext: EvalContext): void {
  runApi(vm, evalApi.postEvaluation(evalContext), {
    successMessage: 'evaluation success',
    onSuccess: (response) => {
      vm.evalResult = response
      vm.evalSummary = evalSummaryFromResult(response)
    },
  })
}

export function postEvaluationBatch(vm: FlagPageVm, batchEvalContext: BatchEvalContext): void {
  runApi(vm, evalApi.postEvaluationBatch(batchEvalContext), {
    successMessage: 'evaluation success',
    onSuccess: (response) => {
      vm.batchEvalResult = response
    },
  })
}

export function syncEvalContextFromFlag(vm: FlagPageVm): void {
  const id = vm.flag.id
  if (id == null) return
  vm.evalContext.flagID = id
  vm.evalContext.flagKey = vm.flag.key
  vm.batchEvalContext.flagIDs = [id]
}

/** Loads flag page context; resets route-local state and bumps load generation (route watcher). */
export function mountFlagPage(vm: FlagPageVm, routeQuery?: Record<string, unknown> | null): void {
  vm.flagPageLoadGen = (vm.flagPageLoadGen ?? 0) + 1
  vm.loaded = false
  vm.activeTab = FLAG_TAB_CONFIG
  vm.historyLoaded = false
  vm.historyKey++
  vm.flagSnapshots = []
  vm.pendingSnapshotScrollId = null
  vm.dialogDeleteFlagVisible = false
  vm.dialogDuplicateFlagVisible = false
  vm.dialogEditDistributionOpen = false
  vm.dialogCreateSegmentOpen = false
  vm.selectedSegment = null
  vm.duplicateInFlight = false
  vm.createInFlight = false

  // No onFailure that sets `loaded`: the Flag.vue evalOnlyMode watcher relies
  // on `loaded` staying false to re-run this mount after a late /health.
  runApi(vm, crudApi.loadFlagPageContext(vm.flagId), {
    onSuccess: (load) => {
      vm.flag = normalizeFlag(load.flag)
      vm.loaded = true
      vm.allTags = load.allTags
      vm.entityTypes = load.entityTypes
      vm.allowCreateEntityType = load.allowCreateEntityType
      syncEvalContextFromFlag(vm)
      if (routeQuery) {
        applyDeepLink(vm, routeQuery)
      }
    },
  })
}
