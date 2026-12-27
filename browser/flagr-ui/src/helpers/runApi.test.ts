import { describe, expect, it, vi } from 'vitest'
import { ApiHttpError } from '@/api/errors'
import { err, ok } from '@/api/result'
import type { ConfirmVm, CreateVm, RunApiVm } from './runApi'
import { confirmAndRunApi, runApi, runCreateApi } from './runApi'

function testVm(overrides: Partial<RunApiVm> = {}): RunApiVm {
  return {
    $message: Object.assign(vi.fn(), {
      error: vi.fn(),
      success: vi.fn(),
      warning: vi.fn(),
    }),
    ...overrides,
  } as RunApiVm
}

describe('runApi', () => {
  it('calls onFailure and presents error when result is not ok', async () => {
    const vm = testVm()
    const onFailure = vi.fn()

    runApi(vm, Promise.resolve(err(new ApiHttpError(400, 'cannot duplicate flag'))), { onFailure })

    await vi.waitFor(() => {
      expect(onFailure).toHaveBeenCalledOnce()
      expect(vm.$message.error).toHaveBeenCalledWith('cannot duplicate flag')
    })
  })

  it.each([
    { name: 'success', result: ok({ id: 1 }) },
    { name: 'failure', result: err(new ApiHttpError(500, 'boom')) },
  ])('skips callbacks but shows the message for a late $name', async ({ result }) => {
    const vm = testVm({ flagPageLoadGen: 1 })
    const callbacks = { onSuccess: vi.fn(), onFailure: vi.fn() }

    runApi(vm, Promise.resolve(result), { ...callbacks, successMessage: 'done' })
    vm.flagPageLoadGen = 2

    await vi.waitFor(() => {
      expect(result.ok ? vm.$message.success : vm.$message.error).toHaveBeenCalledOnce()
    })
    expect(callbacks.onSuccess).not.toHaveBeenCalled()
    expect(callbacks.onFailure).not.toHaveBeenCalled()
  })

  it('calls onSuccess when result is ok', async () => {
    const onSuccess = vi.fn()
    const vm = testVm()

    runApi(vm, Promise.resolve(ok({ id: 1 })), { onSuccess })

    await vi.waitFor(() => {
      expect(onSuccess).toHaveBeenCalledWith({ id: 1 })
    })
  })
})

describe('runCreateApi', () => {
  it.each([
    { name: 'success', result: ok({ id: 1 }) },
    { name: 'failure', result: err(new ApiHttpError(500, 'boom')) },
  ])('ignores a second call until the first settles with $name', async ({ result }) => {
    const vm: CreateVm = { ...testVm(), createInFlight: false }
    const { promise, resolve } = Promise.withResolvers<typeof result>()
    const request = vi.fn(() => promise)

    runCreateApi(vm, request)
    runCreateApi(vm, request)
    expect(request).toHaveBeenCalledOnce()
    expect(vm.createInFlight).toBe(true)

    resolve(result)
    await vi.waitFor(() => expect(vm.createInFlight).toBe(false))
    runCreateApi(vm, request)
    expect(request).toHaveBeenCalledTimes(2)
  })

  it('does not release the guard of a create on the next flag', async () => {
    const vm: CreateVm = { ...testVm({ flagPageLoadGen: 1 }), createInFlight: false }
    runCreateApi(vm, () => Promise.resolve(ok({ id: 1 })), { successMessage: 'done' })
    vm.flagPageLoadGen = 2
    vm.createInFlight = true

    await vi.waitFor(() => expect(vm.$message.success).toHaveBeenCalledOnce())
    expect(vm.createInFlight).toBe(true)
  })
})

describe('confirmAndRunApi', () => {
  it('does not send the request until the user confirms', async () => {
    const { promise, resolve } = Promise.withResolvers<void>()
    const vm: ConfirmVm = { ...testVm(), $confirm: () => promise }
    const request = vi.fn(() => Promise.resolve(ok({ id: 1 })))
    const onSuccess = vi.fn()

    confirmAndRunApi(vm, 'Sure?', request, { onSuccess })
    expect(request).not.toHaveBeenCalled()

    resolve()
    await vi.waitFor(() => {
      expect(onSuccess).toHaveBeenCalledWith({ id: 1 })
    })
    expect(request).toHaveBeenCalledOnce()
  })

  it('never sends the request when the user cancels', async () => {
    const { promise, reject } = Promise.withResolvers<void>()
    const vm: ConfirmVm = { ...testVm(), $confirm: () => promise }
    const request = vi.fn(() => Promise.resolve(ok({ id: 1 })))

    confirmAndRunApi(vm, 'Sure?', request)
    reject(new Error('cancel'))
    await new Promise((done) => setTimeout(done))

    expect(request).not.toHaveBeenCalled()
  })
})
