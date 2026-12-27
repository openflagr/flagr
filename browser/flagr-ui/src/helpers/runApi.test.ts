import { describe, expect, it, vi } from 'vitest'
import { ApiHttpError } from '@/api/errors'
import { err, ok } from '@/api/result'
import type { ConfirmVm, RunApiVm } from './runApi'
import { confirmAndRunApi, runApi } from './runApi'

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

  it('calls onSuccess when result is ok', async () => {
    const onSuccess = vi.fn()
    const vm = testVm()

    runApi(vm, Promise.resolve(ok({ id: 1 })), { onSuccess })

    await vi.waitFor(() => {
      expect(onSuccess).toHaveBeenCalledWith({ id: 1 })
    })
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
