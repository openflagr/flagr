import { test, expect } from '@playwright/test'
import { createFlag, deleteFlag, getSnapshotMaxId, API } from './helpers'

test.describe('Flags list page', () => {
  let createdId = null

  test.afterEach(async () => {
    if (createdId) {
      await deleteFlag(createdId).catch(() => {})
    }
  })

  test('page loads and shows the flags list or empty state', async ({ page }) => {
    await page.goto('/')
    await expect(
      page.locator('[data-testid="flags-table"], [data-testid="flags-empty"]'),
    ).toBeVisible({ timeout: 10000 })
  })

  test('create flag via UI modal', async ({ page }) => {
    await page.goto('/')
    await expect(page.locator('[data-testid="create-flag-btn"]')).toBeVisible({ timeout: 10000 })

    const flagName = `e2e-test-${Date.now()}`

    // Click "Create Flag" button to open the modal
    await page.locator('[data-testid="create-flag-btn"]').click()
    await expect(page.locator('.el-dialog')).toBeVisible({ timeout: 5000 })

    // Fill the description input inside the modal
    await page.locator('input[data-testid="new-flag-input"]').fill(flagName)

    // Click "Create Flag" inside the dialog footer (not the dropdown arrow)
    await page.getByRole('dialog').getByRole('button', { name: 'Create Flag' }).click()

    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })

    // Verify the flag appears exactly once in the list (no duplicates)
    const matchingRows = page.locator('[data-testid="flags-table"] .el-table__row', { hasText: flagName })
    await expect(matchingRows).toHaveCount(1)

    // Capture the flag id for cleanup by reading it back from the API
    const r = await page.request.get(`${API}/flags?description=${encodeURIComponent(flagName)}`)
    if (r.ok()) {
      const list = await r.json()
      if (list.length > 0) createdId = list[0].id
    }
  })

  test('view history of a deleted flag without restoring it', async ({ page }) => {
    const flag = await createFlag({ description: `e2e-deleted-history-${Date.now()}` })
    const flagId = flag.id
    await deleteFlag(flagId)

    await page.goto('/')
    await page.getByText('View deleted flags').click()
    await page.locator(`[data-testid="view-history-${flagId}"]`).click()

    const history = page.locator('[data-testid="deleted-flag-history"]')
    // One entry for the creation, one for the deletion.
    await expect(history.locator('.snapshot-container')).toHaveCount(2)
    await expect(history.locator('.change-groups')).toContainText(flag.description)
    // Copied links open the flag page, which can't load a deleted flag.
    await expect(history.locator('[data-testid^="copy-snapshot-url-btn-"]')).toHaveCount(0)

    const r = await page.request.get(`${API}/flags/${flagId}`)
    expect(r.status()).toBe(404)
  })

  test('search deleted flags without filtering the flags list', async ({ page }) => {
    const stamp = Date.now()
    const live = await createFlag({ description: `e2e-live-${stamp}` })
    createdId = live.id
    const wanted = await createFlag({ description: `e2e-deleted-wanted-${stamp}` })
    const other = await createFlag({ description: `e2e-deleted-other-${stamp}` })
    await deleteFlag(wanted.id)
    await deleteFlag(other.id)

    await page.goto('/')
    await page.getByText('View deleted flags').click()
    const deletedTable = page.locator('[data-testid="deleted-flags-table"]')
    await expect(deletedTable).toContainText(other.description)

    const search = page.locator('input[data-testid="deleted-search-input"]')
    await search.fill(wanted.key)
    await expect(deletedTable.locator('.el-table__row')).toHaveCount(1)
    await expect(deletedTable).toContainText(wanted.description)
    await expect(deletedTable).toContainText(wanted.key)
    await expect(page.locator('[data-testid="flags-table"]')).toContainText(live.description)

    await search.fill(`no-such-flag-${stamp}`)
    await expect(deletedTable).toContainText('No matching deleted flags')

    await search.clear()
    await expect(deletedTable).toContainText(other.description)
  })

  test('search filters the flags list', async ({ page }) => {
    const flagName = `search-flag-${Date.now()}`
    const createResp = await page.request.post(`${API}/flags`, {
      data: { description: flagName }
    })
    expect(createResp.ok()).toBeTruthy()
    const created = await createResp.json()
    createdId = created.id

    await page.goto('/')
    await expect(page.locator('[data-testid="flags-table"]')).toBeVisible({ timeout: 10000 })

    // Search input uses a dedicated data-testid
    const searchInput = page.locator('[data-testid="search-input"]')
    await searchInput.fill(flagName)

    await expect(page.locator('[data-testid="flags-table"]')).toContainText(flagName)
  })
})

test.describe('Flag list cache & snapshot max-id', () => {
  let createdId = null

  test.afterEach(async () => {
    if (createdId) {
      await deleteFlag(createdId).catch(() => {})
    }
  })

  test('GET /flags/snapshots/max_id returns a non-negative integer', async () => {
    const maxId = await getSnapshotMaxId()
    expect(typeof maxId).toBe('number')
    expect(maxId).toBeGreaterThanOrEqual(0)
    expect(Number.isInteger(maxId)).toBe(true)
  })

  test('max-id increases after creating a flag', async () => {
    const before = await getSnapshotMaxId()
    const flag = await createFlag()
    createdId = flag.id

    // Wait for snapshot to be created
    await new Promise(r => setTimeout(r, 500))

    const after = await getSnapshotMaxId()
    expect(after).toBeGreaterThan(before)
  })

  test('flag list loads and caches correctly across navigations', async ({ page }) => {
    // Create a flag first
    const flag = await createFlag()
    createdId = flag.id
    const desc = flag.description

    // First visit — loads flags via API
    await page.goto('/')
    await expect(page.locator('[data-testid="flags-table"]')).toContainText(desc, { timeout: 10000 })

    // Open the flag we created (do not use .first() — parallel workers add other rows)
    await page.goto(`/#/flags/${flag.id}`)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })

    // Navigate back — should use cached flags
    await page.goto('/')
    await expect(page.locator('[data-testid="flags-table"]')).toContainText(desc, { timeout: 10000 })
  })

  test('cached list shows changes made while it was off screen', async ({ page }) => {
    const flag = await createFlag()
    createdId = flag.id
    const row = page.locator('[data-testid="flags-table"]')
    const showList = () => page.locator('.navbar-brand').click()

    await page.goto('/')
    await expect(row).toContainText(flag.description!, { timeout: 10000 })

    // Hash navigation keeps the module-level cache; a page load would drop it.
    await page.evaluate((id) => { location.hash = `#/flags/${id}` }, flag.id)
    await expect(page.locator('input[data-testid="flag-key-input"]')).toBeVisible({ timeout: 10000 })
    const renamed = `renamed-${Date.now()}`
    const res = await page.request.put(`${API}/flags/${flag.id}`, { data: { description: renamed } })
    expect(res.ok()).toBeTruthy()
    await showList()
    await expect(row).toContainText(renamed, { timeout: 5000 })

    await page.evaluate((id) => { location.hash = `#/flags/${id}` }, flag.id)
    await page.locator('[data-testid="delete-flag-btn"]').click()
    await page.getByRole('dialog', { name: 'Delete Flag' }).getByRole('button', { name: 'Confirm' }).click()
    await expect(page.locator('.el-message--success')).toBeVisible({ timeout: 5000 })
    await expect(page.getByText(renamed)).toHaveCount(0, { timeout: 5000 })
    createdId = null
  })
})
