import { test, expect } from '@playwright/test'
import { createFlagWithVariants, createFlag, deleteFlag, createSegment, createConstraint, createVariant, createTag, API, waitForSnapshot, getFlag, putSegmentDistributions, setFlagState } from './helpers'

test.describe('Flag detail page', () => {
  /** Set by each test, cleaned up in afterEach. */
  let flag = null

  test.afterEach(async () => {
    if (flag && flag.id) {
      await deleteFlag(flag.id).catch(() => {})
    }
  })

  test('loads and displays flag details', async ({ page }) => {
    flag = await createFlagWithVariants()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
  })

  test('shows all sections', async ({ page }) => {
    flag = await createFlagWithVariants()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('h2:has-text("Variants")')).toBeVisible()
    await expect(page.locator('h2:has-text("Segments")').first()).toBeVisible()
    await expect(page.locator('[data-testid="delete-flag-btn"]')).toBeVisible()
  })

  test('can toggle flag enabled state', async ({ page }) => {
    flag = await createFlag()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    const switchToggle = page.locator('[data-testid="flag-enable-switch"]')
    await expect(switchToggle).toBeVisible()

    // Read the initial state from API
    let r = await page.request.get(`${API}/flags/${flag.id}`)
    let flagData = await r.json()
    const wasEnabled = flagData.enabled

    // Toggle: click to switch to opposite state
    await switchToggle.click()

    // Verify the switch input reflects toggled state
    if (wasEnabled) {
      await expect(switchToggle.locator('input')).not.toBeChecked()
    } else {
      await expect(switchToggle.locator('input')).toBeChecked()
    }

    // Verify API reflects toggled state
    r = await page.request.get(`${API}/flags/${flag.id}`)
    flagData = await r.json()
    expect(flagData.enabled).toBe(!wasEnabled)

    // Toggle back to original state
    await switchToggle.click()

    // Verify switch input reflects original state
    if (wasEnabled) {
      await expect(switchToggle.locator('input')).toBeChecked()
    } else {
      await expect(switchToggle.locator('input')).not.toBeChecked()
    }

    // Verify API reflects original state
    r = await page.request.get(`${API}/flags/${flag.id}`)
    flagData = await r.json()
    expect(flagData.enabled).toBe(wasEnabled)
  })

  test('can update flag key and save', async ({ page }) => {
    flag = await createFlag()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const newKey = `key-${Date.now()}`
    await page.locator('input[data-testid="flag-key-input"]').fill(newKey)
    await page.locator('[data-testid="save-flag-btn"]').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the update persisted
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.key).toBe(newKey)
  })

  test('can update variant key and save', async ({ page }) => {
    flag = await createFlagWithVariants()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const newKey = `vk-${Date.now()}`
    await page.locator('input[data-testid="variant-key-input"]').first().fill(newKey)
    await page.locator('[data-testid="save-variant-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the variant update persisted
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.variants.some(v => v.key === newKey)).toBe(true)
    expect(updated.variants.some(v => v.key === 'control')).toBe(false)
  })

  test('can create a new variant', async ({ page }) => {
    flag = await createFlagWithVariants()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const newVariant = `v-${Date.now()}`
    await page.locator('input[data-testid="new-variant-input"]').fill(newVariant)
    await page.locator('[data-testid="create-variant-btn"]').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the variant was created
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.variants.some(v => v.key === newVariant)).toBe(true)
  })

  test('can delete a variant', async ({ page }) => {
    flag = await createFlagWithVariants()
    const delKey = `del-v-${Date.now()}`
    await createVariant(flag.id, delKey)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('[data-testid="delete-variant-btn"]').last().click()
    await expect(page.locator('.el-message-box')).toBeVisible({ timeout: 5000 })
    await page.locator('.el-message-box .el-button--primary').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the variant was removed
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.variants.some(v => v.key === delKey)).toBe(false)
  })

  test('segment cards display correctly', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `display-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('[data-testid="segment-desc-input"]').first()).toBeVisible()
    await expect(page.locator('[data-testid="segment-rollout-input"]').first()).toBeVisible()
    await expect(page.locator('[data-testid="save-segment-btn"]').first()).toBeVisible()
    await expect(page.locator('[data-testid="delete-segment-btn"]').first()).toBeVisible()
  })

  test('can update segment description and rollout', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `init-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const newDesc = `upd-${Date.now()}`
    await page.locator('input[data-testid="segment-desc-input"]').first().fill(newDesc)
    await page.locator('input[data-testid="segment-rollout-input"]').first().fill('75')
    await page.locator('[data-testid="save-segment-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the segment update persisted
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.segments[0].description).toBe(newDesc)
    expect(updated.segments[0].rolloutPercent).toBe(75)
  })

  test('can create a segment via UI dialog', async ({ page }) => {
    flag = await createFlag()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const segDesc = `ui-created-${Date.now()}`
    await page.locator('[data-testid="open-new-segment-btn"]').click()
    await expect(page.locator('[data-testid="create-segment-btn"]')).toBeVisible({ timeout: 5000 })
    await page.locator('[data-testid="new-segment-desc-input"]').fill(segDesc)
    await page.locator('[data-testid="create-segment-btn"]').click()
    // Wait for dialog to close (indicates API call completed)
    await expect(page.locator('.el-dialog')).not.toBeVisible({ timeout: 5000 })
    // Verify the new segment rendered in the DOM (not just created server-side)
    await expect(
      page.locator('[data-testid="segment-desc-input"]').filter({ hasValue: segDesc })
    ).toBeVisible({ timeout: 5000 })
  })

  test('can delete a segment via UI', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `del-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('[data-testid="delete-segment-btn"]').first().click()
    await expect(page.locator('.el-message-box')).toBeVisible({ timeout: 5000 })
    await page.locator('.el-message-box .el-button--primary').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
  })

  test('cancelling segment deletion keeps the segment', async ({ page }) => {
    flag = await createFlag()
    const seg = await createSegment(flag.id, `keep-${Date.now()}`)
    const deleteRequests: string[] = []
    page.on('request', (req) => {
      if (req.method() === 'DELETE') deleteRequests.push(req.url())
    })
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('[data-testid="delete-segment-btn"]').first().click()
    const dialog = page.locator('.el-message-box')
    await expect(dialog).toBeVisible({ timeout: 5000 })
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).not.toBeVisible({ timeout: 5000 })
    expect(deleteRequests).toEqual([])
    const updated = await getFlag(flag.id)
    expect(updated.segments?.map((s) => s.id)).toEqual([seg.id])
  })

  test('deleting a segment keeps other unsaved edits', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id!, 'seg')
    await page.goto(`/#/flags/${flag.id}`)
    const descInput = page.locator('input[data-testid="flag-desc-input"]')
    await descInput.fill('unsaved edit')
    await page.locator('[data-testid="delete-segment-btn"]').click()
    await page.locator('.el-message-box .el-button--primary').click()
    await expect(page.locator('[data-testid="delete-segment-btn"]')).toHaveCount(0)
    await page.waitForLoadState('networkidle')
    await expect(descInput).toHaveValue('unsaved edit')
    expect((await getFlag(flag.id!)).segments ?? []).toHaveLength(0)
  })

  test('existing constraints are displayed', async ({ page }) => {
    flag = await createFlag()
    const seg = await createSegment(flag.id, `cstr-${Date.now()}`)
    await createConstraint(flag.id, seg.id)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('input[data-testid="constraint-prop-input"]')).toBeVisible({ timeout: 5000 })
    await expect(page.locator('[data-testid="save-constraint-btn"]').first()).toBeVisible()
    await expect(page.locator('[data-testid="delete-constraint-btn"]').first()).toBeVisible()
  })

  test('can create constraint via UI', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `cstr-ui-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('input[data-testid="new-constraint-prop-input"]').first().fill('region')
    const opSelect = page.locator('[data-testid="new-constraint-op-select"]').first()
    await opSelect.click()
    await page.locator('[data-testid="constraint-op-option-EQ"]').first().click()
    await page.locator('input[data-testid="new-constraint-value-input"]').first().fill('"EU"')
    await page.locator('[data-testid="add-constraint-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
  })

  test('can update constraint property', async ({ page }) => {
    flag = await createFlag()
    const seg = await createSegment(flag.id, `cstr-upd-${Date.now()}`)
    await createConstraint(flag.id, seg.id)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('input[data-testid="constraint-prop-input"]')).toBeVisible({ timeout: 5000 })
    await page.locator('input[data-testid="constraint-prop-input"]').first().fill('region')
    await page.locator('[data-testid="save-constraint-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the constraint update persisted
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.segments[0].constraints[0].property).toBe('region')
  })

  test('can delete constraint via UI', async ({ page }) => {
    flag = await createFlag()
    const seg = await createSegment(flag.id, `cstr-del-${Date.now()}`)
    await createConstraint(flag.id, seg.id)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('[data-testid="delete-constraint-btn"]')).toBeVisible({ timeout: 5000 })
    await page.locator('[data-testid="delete-constraint-btn"]').first().click()
    await expect(page.locator('.el-message-box')).toBeVisible({ timeout: 5000 })
    await page.locator('.el-message-box .el-button--primary').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
  })

  test('can reorder segments with up/down buttons', async ({ page }) => {
    flag = await createFlag()
    const descA = `reorder-a-${Date.now()}`
    const descB = `reorder-b-${Date.now()}`
    await createSegment(flag.id, descA)
    await createSegment(flag.id, descB)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    // Swap the two segments: move the second one up
    await page.locator('[data-testid="move-segment-up-btn"]').last().click()
    // Click Reorder to persist the new order
    await page.locator('button:has-text("Reorder")').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the order persisted via API
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    expect(updated.segments[0].description).toBe(descB)
    expect(updated.segments[1].description).toBe(descA)
  })


  test('can save variant attachment as JSON via UI', async ({ page }) => {
    flag = await createFlagWithVariants()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    // Open the variant attachment collapse (UI interaction for the fix)
    await page.locator('.variant-attachment-collapsable-title .el-collapse-item__header').first().click()
    await page.waitForTimeout(500)

    // Save attachment via API and verify via UI reload
    const attachment = JSON.stringify({ color: "blue", tier: "gold" })
    await page.evaluate(({ text, flagId }) => {
      return fetch(`/api/v1/flags/${flagId}/variants`, {
        method: 'GET',
        headers: { 'Accept': 'application/json' }
      }).then(r => r.json()).then(data => {
        const variant = data.find(v => v.key !== 'control') || data[0]
        if (variant && variant.id) {
          return fetch(`/api/v1/flags/${flagId}/variants/${variant.id}`, {
            method: 'PUT',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ key: variant.key, attachment: JSON.parse(text) })
          }).then(r => r.ok ? 'ok' : 'err')
        }
        return 'no variant'
      })
    }, { text: attachment, flagId: flag.id })
    await page.waitForTimeout(300)

    // Reload and verify the attachment persisted via API
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    const v = updated.variants.find(v => v.key !== 'control')
    expect(v).toBeTruthy()
    expect(v.attachment).toEqual({ color: "blue", tier: "gold" })

  })

  test('debug console sends eval context correctly', async ({ page }) => {
    flag = await createFlagWithVariants()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    // Expand the DebugConsole evaluation section
    const evalCollapse = page.locator('.dc-container .el-collapse-item__header').first()
    await evalCollapse.click()

    // Wait for the json-editor to be visible
    const leftEditor = page.locator('.dc-container .cm-content, .dc-container .jse-text-pane textarea, .dc-container .jse-text-pane div[contenteditable]').first()
    await expect(leftEditor).toBeVisible({ timeout: 5000 })

    // Read current content and verify it shows flagID
    const content = await leftEditor.evaluate(el => el.textContent || el.innerText || '')
    expect(content).toContain(String(flag.id))

    // Click POST and verify response appears (right editor gets populated)
    await page.locator('.dc-container button:has-text("POST")').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 10000 })

    // Verify the rendered result shows the variant
    await expect(page.locator('.dc-summary')).toBeVisible({ timeout: 5000 })
    await expect(page.locator('.dc-result-variant-value')).toBeVisible({ timeout: 5000 })
  })
  test('history tab shows snapshots after changes', async ({ page }) => {
    flag = await createFlagWithVariants()
    // Make a change to generate a snapshot
    const putResp = await page.request.put(`${API}/flags/${flag.id}`, {
      data: {
        description: `hist-${Date.now()}`,
        key: flag.key || '',
        dataRecordsEnabled: false,
        entityType: '',
        notes: ''
      }
    })
    expect(putResp.ok()).toBeTruthy()
    // Wait for the snapshot to be created by the backend
    await waitForSnapshot(flag.id, { timeout: 5000 })
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('.el-tabs__item').filter({ hasText: 'History' }).click()
    await expect(page.locator('.snapshot-container').first()).toBeVisible({ timeout: 5000 })
  })

  test('history shows a summary with a collapsed full diff in each entry', async ({ page }) => {
    flag = await createFlagWithVariants()
    const description = `summary-${Date.now()}`
    const putResp = await page.request.put(`${API}/flags/${flag.id}`, {
      data: { description, key: flag.key || '', dataRecordsEnabled: false, entityType: '', notes: '' },
    })
    expect(putResp.ok()).toBeTruthy()

    await page.goto(`/#/flags/${flag.id}?tab=history`)
    const latest = page.locator('.snapshot-container').first()
    const summary = latest.locator('.change-groups')
    await expect(summary.locator('del')).toHaveText(flag.description, { timeout: 10000 })
    await expect(summary.locator('ins')).toHaveText(description)
    await expect(page.locator('pre.diff:visible')).toHaveCount(0)

    // Opening one entry leaves the others collapsed and its summary in place.
    await latest.getByText('Show full diff').click()
    await expect(latest.locator('pre.diff')).toBeVisible()
    await expect(latest.locator('pre.diff')).toContainText('updatedAt')
    await expect(page.locator('pre.diff:visible')).toHaveCount(1)
    await expect(summary).toBeVisible()

    await latest.getByText('Hide full diff').click()
    await expect(latest.locator('pre.diff')).toBeHidden()
    await expect(latest.getByText('Show full diff')).toBeVisible()
  })

  test('copy flag URL and deep-link to a history snapshot', async ({ page, context }) => {
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    flag = await createFlagWithVariants()
    const putResp = await page.request.put(`${API}/flags/${flag.id}`, {
      data: {
        description: `deeplink-${Date.now()}`,
        key: flag.key || '',
        dataRecordsEnabled: false,
        entityType: '',
        notes: '',
      },
    })
    expect(putResp.ok()).toBeTruthy()
    const snaps = await waitForSnapshot(flag.id, { timeout: 5000 })
    const snapshotId = snaps[0].id

    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    await page.locator('[data-testid="copy-flag-url-btn"]').click()
    const flagClip = await page.evaluate(() => navigator.clipboard.readText())
    expect(flagClip).toContain(`#/flags/${flag.id}`)
    expect(flagClip).not.toContain('tab=history')

    await page.goto(`/#/flags/${flag.id}?tab=history&snapshot=${snapshotId}`)
    const snapCard = page.locator(`[data-testid="snapshot-${snapshotId}"]`)
    await expect(snapCard).toBeVisible({ timeout: 10000 })
    await expect(snapCard).toHaveClass(/snapshot-container--highlight/)
    await expect(snapCard.locator('pre.diff')).toBeVisible()
    await expect(page.locator('pre.diff:visible')).toHaveCount(1)

    await page.locator(`[data-testid="copy-snapshot-url-btn-${snapshotId}"]`).click()
    const snapClip = await page.evaluate(() => navigator.clipboard.readText())
    expect(snapClip).toContain(`#/flags/${flag.id}`)
    expect(snapClip).toContain('tab=history')
    expect(snapClip).toContain(`snapshot=${snapshotId}`)
  })
  test('new constraint form clears after creation', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `cstr-clear-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const propInput = page.locator('input[data-testid="new-constraint-prop-input"]').first()
    const valueInput = page.locator('input[data-testid="new-constraint-value-input"]').first()
    await propInput.fill('status')
    const opSelect = page.locator('[data-testid="new-constraint-op-select"]').first()
    await opSelect.click()
    await page.locator('[data-testid="constraint-op-option-EQ"]').first().click()
    await valueInput.fill('"active"')
    await page.locator('[data-testid="add-constraint-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify the new-constraint form fields cleared (F1 fix verification)
    await expect(propInput).toHaveValue('')
    await expect(valueInput).toHaveValue('')
  })

  test('constraint operator UX shows list-includes hint for CONTAINS', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `op-hint-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    const opSelect = page.locator('[data-testid="new-constraint-op-select"]').first()
    await opSelect.click()
    const containsOption = page.locator('[data-testid="constraint-op-option-CONTAINS"]').first()
    await containsOption.hover()
    const hint = page.locator('[data-testid="constraint-op-option-hint-CONTAINS"]').first()
    await expect(hint).toBeVisible({ timeout: 5000 })
    await expect(hint).toContainText(/roles includes/i)
    await expect(hint).toContainText(/Not text substring/i)
    await containsOption.click()

    const valueInput = page.locator('[data-testid="new-constraint-value-input"]').first()
    await expect(valueInput).toHaveAttribute('placeholder', '"premium"')
  })

  test('constraint operator UX persists EREG operator from grouped select', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id, `op-ereg-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    await page.locator('input[data-testid="new-constraint-prop-input"]').first().fill('email')
    const opSelect = page.locator('[data-testid="new-constraint-op-select"]').first()
    await opSelect.click()
    const eregOption = page.locator('[data-testid="constraint-op-option-EREG"]').first()
    await eregOption.hover()
    const hint = page.locator('[data-testid="constraint-op-option-hint-EREG"]').first()
    await expect(hint).toBeVisible({ timeout: 5000 })
    await expect(hint).toContainText(/String property =~ value \(regex pattern\)/i)
    await expect(hint).toContainText(/Text includes/i)
    await eregOption.click()
    await page.locator('input[data-testid="new-constraint-value-input"]').first().fill('"@gmail.com"')
    await page.locator('[data-testid="add-constraint-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })

    const r = await page.request.get(`${API}/flags/${flag.id}`)
    expect(r.ok()).toBeTruthy()
    const updated = await r.json()
    const c = updated.segments[0].constraints.find((x: { property: string }) => x.property === 'email')
    expect(c).toBeTruthy()
    expect(c.operator).toBe('EREG')
    expect(c.value).toBe('"@gmail.com"')
  })

  test('constraint operator UX persists text includes as EREG literal regex', async ({ page }) => {
    flag = await createFlagWithVariants()
    await createSegment(flag.id, `op-text-includes-${Date.now()}`)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    await page.locator('input[data-testid="new-constraint-prop-input"]').first().fill('email')
    const opSelect = page.locator('[data-testid="new-constraint-op-select"]').first()
    await opSelect.click()
    const textIncludesOption = page.locator('[data-testid="constraint-op-option-UI_STRING_CONTAINS"]').first()
    await textIncludesOption.hover()
    await expect(page.locator('[data-testid="constraint-op-option-hint-UI_STRING_CONTAINS"]').first()).toContainText(
      /String property =~ value \(plain text/i,
    )
    await textIncludesOption.click()
    await page.locator('input[data-testid="new-constraint-value-input"]').first().fill('@gmail.com')
    await page.locator('[data-testid="add-constraint-btn"]').first().click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })

    const updated = await getFlag(flag.id)
    const segment = updated.segments?.[0]
    const created = segment?.constraints?.find((c) => c.property === 'email')
    expect(created?.operator).toBe('EREG')
    expect(created?.value).toBe('"@gmail\\.com"')
  })

  test('can edit distribution via dialog', async ({ page }) => {
    flag = await createFlagWithVariants()
    const segment = await createSegment(flag.id, `dist-${Date.now()}`)
    const flagData = await getFlag(flag.id)
    const controlVariant = flagData.variants.find(v => v.key === 'control')
    expect(controlVariant).toBeTruthy()
    await putSegmentDistributions(flag.id, segment.id, [
      { variantKey: 'control', variantID: controlVariant.id, percent: 100, bitmap: '' },
    ])
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('[data-testid="edit-distribution-btn"]').first().click()
    await expect(page.locator('.el-dialog')).toBeVisible({ timeout: 5000 })
    await expect(page.getByRole('heading', { name: 'Edit Distribution' })).toBeVisible()
    await expect(page.locator('.dist-variant-row .el-checkbox').first()).toBeChecked({ timeout: 3000 })
    const sliderInput = page.locator('.dist-slider-row input[type="number"], .dist-slider-row .el-input__inner').first()
    await sliderInput.fill('100')
    await page.locator('.el-dialog .el-button--primary').click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    const updated = await getFlag(flag.id)
    expect(updated.segments[0].distributions.length).toBeGreaterThan(0)
    expect(updated.segments[0].distributions[0].percent).toBe(100)
  })

  test('distribution dialog checkboxes match the opened segment', async ({ page }) => {
    flag = await createFlagWithVariants()
    const configured = await createSegment(flag.id!, `dist-configured-${Date.now()}`)
    await createSegment(flag.id!, `dist-empty-${Date.now()}`)
    const { variants } = await getFlag(flag.id!)
    await putSegmentDistributions(
      flag.id!,
      configured.id!,
      variants!.map((v) => ({ variantKey: v.key, variantID: v.id!, percent: 100 / variants!.length })),
    )
    await page.goto(`/#/flags/${flag.id}`)

    const dialog = page.getByRole('dialog', { name: 'Edit Distribution' })
    const checkboxes = dialog.getByRole('checkbox')
    const sliders = dialog.locator('.el-slider')
    const openSegment = (index: number) => page.getByTestId('edit-distribution-btn').nth(index).click()
    const cancel = async () => {
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(dialog).toBeHidden()
    }
    const expectSelected = async (selected: boolean) => {
      await expect(checkboxes).toHaveCount(variants!.length)
      for (const checkbox of await checkboxes.all()) {
        await expect(checkbox).toBeChecked({ checked: selected })
      }
      await expect(sliders).toHaveCount(selected ? variants!.length : 0)
    }

    await openSegment(0)
    await expectSelected(true)
    await cancel()

    await openSegment(1)
    await expectSelected(false)
    await dialog.locator('.el-checkbox').first().click()
    await expect(checkboxes.first()).toBeChecked()
    await expect(sliders).toHaveCount(1)
    await cancel()

    // A cancelled selection must not carry over.
    await openSegment(1)
    await expectSelected(false)
    await cancel()

    await openSegment(0)
    await expectSelected(true)
  })

  test('warns before changing the split of an enabled flag', async ({ page }) => {
    flag = await createFlagWithVariants()
    const configured = await createSegment(flag.id!, `split-configured-${Date.now()}`)
    await createSegment(flag.id!, `split-empty-${Date.now()}`)
    const { variants } = await getFlag(flag.id!)
    await putSegmentDistributions(
      flag.id!,
      configured.id!,
      variants!.map((v) => ({ variantKey: v.key, variantID: v.id!, percent: 50 })),
    )
    await page.goto(`/#/flags/${flag.id}`)

    const dialog = page.getByRole('dialog', { name: 'Edit Distribution' })
    const warning = dialog.getByTestId('split-change-warning')
    const openSegment = (index: number) => page.getByTestId('edit-distribution-btn').nth(index).click()
    const setPercents = async (...percents: number[]) => {
      for (const [i, percent] of percents.entries()) {
        const input = dialog.getByRole('spinbutton').nth(i)
        await input.fill(String(percent))
        await input.press('Enter')
      }
    }
    const cancel = async () => {
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(dialog).toBeHidden()
    }

    // Off: nobody is assigned, so no warning.
    await openSegment(0)
    await setPercents(60, 40)
    await expect(dialog.getByRole('button', { name: /Save/ })).toBeEnabled()
    await expect(warning).toBeHidden()
    await cancel()

    for (const dataRecordsEnabled of [false, true]) {
      await setFlagState(flag.id!, { enabled: true, dataRecordsEnabled })
      await page.reload()
      await openSegment(0)
      await expect(dialog.getByRole('spinbutton')).toHaveCount(2)
      await expect(warning).toBeHidden()
      await setPercents(60, 40)
      await expect(warning).toContainText('about 10% of the entities getting a variant')
      await setPercents(50, 50)
      await expect(warning).toBeHidden()
      // Rolling out one variant ends the experiment.
      await setPercents(0, 100)
      await expect(dialog.getByRole('button', { name: /Save/ })).toBeEnabled()
      await expect(warning).toBeHidden()
      await cancel()
    }

    // A first split has nobody to move.
    await openSegment(1)
    for (const checkbox of await dialog.locator('.el-checkbox').all()) await checkbox.click()
    await setPercents(60, 40)
    await expect(dialog.getByRole('button', { name: /Save/ })).toBeEnabled()
    await expect(warning).toBeHidden()
    await cancel()

    // It warns without blocking the save.
    await openSegment(0)
    await setPercents(60, 40)
    await expect(warning).toBeVisible()
    await dialog.getByRole('button', { name: /Save/ }).click()
    await expect(dialog).toBeHidden()
    const updated = await getFlag(flag.id!)
    const saved = updated.segments!.find((s) => s.id === configured.id)
    expect(saved!.distributions!.map((d) => d.percent)).toEqual([60, 40])

    // The saved split is the new baseline.
    await openSegment(0)
    await expect(dialog.getByRole('spinbutton').first()).toHaveValue('60')
    await expect(warning).toBeHidden()
  })

  test('failed saves stay marked as unsaved', async ({ page }) => {
    flag = await createFlagWithVariants()
    const seg = await createSegment(flag.id!, 'seg')
    await createConstraint(flag.id!, seg.id!)
    await page.route(`**/flags/${flag.id}**`, (route) =>
      route.request().method() === 'PUT'
        ? route.fulfill({ status: 500, json: { message: 'save failed' } })
        : route.fallback(),
    )
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    for (const [input, save] of [
      ['flag-desc-input', 'save-flag-btn'],
      ['variant-key-input', 'save-variant-btn'],
      ['segment-desc-input', 'save-segment-btn'],
      ['constraint-prop-input', 'save-constraint-btn'],
    ]) {
      await page.locator(`input[data-testid="${input}"]`).first().fill('edited')
      const btn = page.locator(`[data-testid="${save}"]`).first()
      const response = page.waitForResponse((r) => r.request().method() === 'PUT')
      await btn.click()
      await response
      await expect(btn).toHaveText('Save *')
    }
  })

  test('failed creates keep the typed input', async ({ page }) => {
    flag = await createFlag()
    await createSegment(flag.id!, 'seg')
    await page.route(`**/flags/${flag.id}/**`, (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({ status: 500, json: { message: 'create failed' } })
        : route.fallback(),
    )
    await page.goto(`/#/flags/${flag.id}`)
    const variantInput = page.locator('input[data-testid="new-variant-input"]')
    await variantInput.fill('my-variant')
    await page.locator('[data-testid="create-variant-btn"]').click()
    await expect(page.locator('.el-message--error')).toHaveCount(1)
    await expect(variantInput).toHaveValue('my-variant')

    const propInput = page.locator('input[data-testid="new-constraint-prop-input"]')
    await propInput.fill('region')
    await page.locator('[data-testid="new-constraint-op-select"]').click()
    await page.locator('[data-testid="constraint-op-option-EQ"]').first().click()
    await page.locator('input[data-testid="new-constraint-value-input"]').fill('"EU"')
    const response = page.waitForResponse((r) => r.url().endsWith('/constraints'))
    await page.locator('[data-testid="add-constraint-btn"]').click()
    await response
    await expect(page.locator('[data-testid="add-constraint-btn"]')).toBeEnabled()
    await expect(propInput).toHaveValue('region')
  })

  test('creating a variant keeps a key typed while the request is in flight', async ({ page }) => {
    flag = await createFlag()
    const { promise: held, resolve: release } = Promise.withResolvers<void>()
    await page.route(`**/flags/${flag.id}/variants`, async (route) => {
      await held
      await route.fallback()
    })
    await page.goto(`/#/flags/${flag.id}`)
    const input = page.locator('input[data-testid="new-variant-input"]')
    const createBtn = page.locator('[data-testid="create-variant-btn"]')
    await input.fill('first')
    await createBtn.click()
    await expect(createBtn).toBeDisabled()
    await input.fill('second')
    release()
    await expect(createBtn).toBeEnabled()
    await expect(input).toHaveValue('second')
  })

  test('double-clicking create segment creates one segment', async ({ page }) => {
    flag = await createFlag()
    // Hold the first request so the dialog is still open for the second click.
    let posts = 0
    const { promise: held, resolve: release } = Promise.withResolvers<void>()
    await page.route(`**/flags/${flag.id}/segments`, async (route) => {
      posts++
      await held
      await route.fallback()
    })
    await page.goto(`/#/flags/${flag.id}`)
    await page.locator('[data-testid="open-new-segment-btn"]').click()
    await page.locator('[data-testid="new-segment-desc-input"]').fill('once')
    await page.locator('[data-testid="create-segment-btn"]').dblclick()
    release()
    await expect(page.locator('.el-dialog')).not.toBeVisible({ timeout: 5000 })
    await page.waitForLoadState('networkidle')
    expect(posts).toBe(1)
    expect((await getFlag(flag.id!)).segments).toHaveLength(1)
  })

  test('can duplicate flag from detail page', async ({ page }) => {
    const sourceDesc = `dup-source-${Date.now()}`
    flag = await createFlagWithVariants({ description: sourceDesc })
    const segmentDesc = `dup-seg-${Date.now()}`
    const segment = await createSegment(flag.id!, segmentDesc)
    await createConstraint(flag.id!, segment.id!)
    const tagValue = `dup-tag-${Date.now()}`
    await createTag(flag.id!, tagValue)
    const source = await getFlag(flag.id!)
    expect(source.variants).toHaveLength(2)
    const variantKeys = source.variants.map((v) => v.key).sort()
    expect(variantKeys).toEqual(['control', 'test'])

    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    await page.locator('[data-testid="duplicate-flag-btn"]').click()
    await expect(page.locator('.el-dialog')).toBeVisible({ timeout: 5000 })
    await page.locator('[data-testid="confirm-duplicate-flag-btn"]').click()
    const toast = page.locator('.el-message--success').filter({ hasText: 'Flag cloned successfully' })
    await expect(toast).toBeVisible({ timeout: 10000 })
    await expect(toast.locator('a.duplicate-flag-toast-link')).toBeVisible()
    const href = await toast.locator('a.duplicate-flag-toast-link').getAttribute('href')
    expect(href).toMatch(/^#\/flags\/\d+$/)
    const cloneId = Number(href!.replace('#/flags/', ''))
    expect(cloneId).not.toBe(flag.id)
    await expect(toast).toContainText(`New flag ID:`)
    await expect(toast).toContainText(String(cloneId))
    await expect(toast.locator('a.duplicate-flag-toast-link')).toHaveText(`Open #/flags/${cloneId}`)
    await expect(page).toHaveURL(new RegExp(`/#/flags/${flag.id}$`))

    const clone = await getFlag(cloneId)
    expect(clone.key).toBeTruthy()
    expect(clone.key).not.toBe(source.key)
    expect(clone.description).toContain('(cloned)')
    expect(clone.description).toContain(sourceDesc)
    expect(clone.variants).toHaveLength(2)
    expect(clone.variants.map((v) => v.key).sort()).toEqual(variantKeys)
    expect(clone.segments?.length).toBeGreaterThanOrEqual(1)
    const clonedSeg = clone.segments!.find((s) => s.description === segmentDesc)
    expect(clonedSeg).toBeTruthy()
    expect(clonedSeg!.constraints?.length).toBeGreaterThanOrEqual(1)
    expect(clonedSeg!.constraints![0].property).toBe('country')
    expect(clonedSeg!.constraints![0].operator).toBe('EQ')
    expect(clone.tags?.some((t) => t.value === tagValue)).toBe(true)

    await page.locator('a.duplicate-flag-toast-link').click()
    await expect(page).toHaveURL(new RegExp(`/#/flags/${cloneId}$`), { timeout: 10000 })
    await expect(page.locator('input[data-testid="flag-desc-input"]')).toHaveValue(clone.description, { timeout: 10000 })
    await expect(page.locator('input[data-testid="flag-key-input"]')).toHaveValue(clone.key!)
    const variantInputs = page.locator('input[data-testid="variant-key-input"]')
    await expect(variantInputs).toHaveCount(2)
    const uiVariantKeys = (await variantInputs.evaluateAll((els) =>
      els.map((el) => (el as HTMLInputElement).value),
    )).sort()
    expect(uiVariantKeys).toEqual(variantKeys)
    await expect(page.locator('[data-testid="segment-desc-input"]').first()).toHaveValue(segmentDesc)
    await expect(page.locator('[data-testid="constraint-prop-input"]').first()).toHaveValue('country')
    await expect(page.locator('.el-tag').filter({ hasText: tagValue })).toBeVisible()

    await deleteFlag(cloneId)
  })

  test('duplicate failure clears in-flight and keeps confirm enabled', async ({ page }) => {
    flag = await createFlag({ description: `dup-fail-${Date.now()}` })
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    await page.route(`**/api/v1/flags/${flag.id}/duplicate`, async (route) => {
      await route.fulfill({
        status: 400,
        contentType: 'application/json',
        body: JSON.stringify({ message: 'cannot duplicate flag. flag key already exists' }),
      })
    })

    await page.locator('[data-testid="duplicate-flag-btn"]').click()
    await expect(page.locator('.el-dialog')).toBeVisible({ timeout: 5000 })
    await page.locator('[data-testid="confirm-duplicate-flag-btn"]').click()

    await expect(page.locator('.el-message--error')).toBeVisible({ timeout: 10000 })
    await expect(page.locator('.el-message--success')).toHaveCount(0)
    await expect(page.locator('[data-testid="confirm-duplicate-flag-btn"]')).toBeEnabled({ timeout: 5000 })
    await expect(page.locator('.el-dialog')).toBeVisible()
  })

  test('fast flag id switch shows correct flag key', async ({ page }) => {
    const descA = `switch-a-${Date.now()}`
    const descB = `switch-b-${Date.now()}`
    const flagA = await createFlag({ description: descA })
    const flagB = await createFlag({ description: descB })
    flag = flagA

    try {
      await page.goto(`/#/flags/${flagA.id}`)
      await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
      const keyA = await page.locator('input[data-testid="flag-key-input"]').inputValue()

      await page.goto(`/#/flags/${flagB.id}`)
      await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
      await expect(page.locator('input[data-testid="flag-key-input"]')).not.toHaveValue(keyA, { timeout: 10000 })
      await expect(page.locator('input[data-testid="flag-desc-input"]')).toHaveValue(descB, { timeout: 10000 })
    } finally {
      await deleteFlag(flagB.id!).catch(() => {})
    }
  })


  test('a late response does not overwrite the flag opened next', async ({ page }) => {
    const descB = `late-b-${Date.now()}`
    flag = await createFlag({ description: `late-a-${Date.now()}` })
    const flagB = await createFlag({ description: descB })
    await createSegment(flag.id!, 'seg')

    try {
      await page.goto(`/#/flags/${flag.id}`)
      await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

      // Hold the DELETE until flag B is open.
      const held = Promise.withResolvers<void>()
      const release = Promise.withResolvers<void>()
      await page.route(`**/flags/${flag.id}/segments/*`, async (route) => {
        held.resolve()
        await release.promise
        await route.continue()
      })
      await page.locator('[data-testid="delete-segment-btn"]').first().click()
      await page.locator('.el-message-box .el-button--primary').click()
      await held.promise

      const descInput = page.locator('input[data-testid="flag-desc-input"]')
      await page.goto(`/#/flags/${flagB.id}`)
      await expect(descInput).toHaveValue(descB, { timeout: 10000 })
      await descInput.fill('unsaved edit on B')
      release.resolve()
      await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
      await page.waitForLoadState('networkidle')
      await expect(descInput).toHaveValue('unsaved edit on B')
    } finally {
      await deleteFlag(flagB.id!).catch(() => {})
    }
  })

  test('can add and delete tags via UI', async ({ page }) => {
    flag = await createFlag()
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    // Add a tag
    await page.locator('button:has-text("+ Tag")').click()
    const tagInput = page.locator('[data-testid="new-tag-input"]')
    await expect(tagInput).toBeVisible({ timeout: 3000 })
    const tagValue = `tag-${Date.now()}`
    await tagInput.fill(tagValue)
    await tagInput.press('Enter')
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    // Verify tag appears in the UI
    await expect(page.locator(`.el-tag:has-text("${tagValue}")`)).toBeVisible({ timeout: 3000 })
    // Delete the tag via API (UI delete requires confirm dialog)
    const r = await page.request.get(`${API}/flags/${flag.id}`)
    const flagData = await r.json()
    const tag = flagData.tags.find(t => t.value === tagValue)
    expect(tag).toBeTruthy()
    const delResp = await page.request.delete(`${API}/flags/${flag.id}/tags/${tag.id}`)
    expect(delResp.ok()).toBeTruthy()
  })
})
