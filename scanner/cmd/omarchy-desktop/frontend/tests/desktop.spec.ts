import { expect, test } from '@playwright/test'

const steps = [
  'Welcome', 'System overview', 'Applications', 'Developer tools', 'Files + settings',
  'Linux target', 'Compatibility plan', 'Backup + verify', 'Restore progress', 'Summary',
]

async function installBridgeMock(page: import('@playwright/test').Page) {
  await page.addInitScript(() => {
    const listeners = new Map<string, ((event: any) => void)[]>()
    const runtime = {
      EventsOn(name: string, callback: (event: any) => void) {
        listeners.set(name, [...(listeners.get(name) || []), callback])
        return () => listeners.set(name, (listeners.get(name) || []).filter((listener) => listener !== callback))
      },
      emit(name: string, event: any) { for (const listener of listeners.get(name) || []) listener(event) },
    }
    const app = {
      GetSystemInfo: async () => ({ OS: 'linux', Home: '/home/test' }),
      Scan: async () => {
        runtime.emit('scan:progress', { Phase: 'scan', Status: 'running', Message: 'Scanning' })
        await new Promise((resolve) => setTimeout(resolve, 400))
        return {
          DetectedApps: [{ ID: 'winget:Git.Git', Name: 'Git', Publisher: 'Git Project' }],
          Coverage: [{ Category: 'applications', Status: 'partial', Reason: 'limited' }],
          Notes: [],
          Diagnostics: [{ Category: 'developer-tools', Severity: 'info', Message: 'Fixture diagnostic' }],
          Setup: {
            runtimes: { Node: '22.1' },
            git_repos: [{ target_rel_path: 'work/project', remote_url: 'https://example.test/project.git', branch: 'main' }],
          },
        }
      },
      ChooseDirectory: async () => '/tmp/migration-bundle',
      InspectBundle: async () => ({ Manifest: { selection: { sensitive_payload: { included: true } } } }),
      BuildPlan: async (_dir: string, targetID: string) => ({
        target_id: targetID,
        actions: [{ id: 'pkg:demo', title: 'Install demo', requires_net: true, requires_root: true }],
        preflight: { blockers: [] },
        unsupported: [],
        rollback_note: 'Package actions may not be reversible.',
      }),
      Restore: async () => ({ results: [{ action_id: 'pkg:demo', status: 'completed', message: 'installed' }] }),
      RestoreVault: async () => ({ results: [{ name: '.ssh/id_ed25519', status: 'completed', message: 'restored' }] }),
      ExportBundle: async (...args: unknown[]) => {
        localStorage.setItem('lastExportArgs', JSON.stringify(args))
        return { directory: '/tmp/migration-bundle', bundle_id: 'fixture', manifest_digest: 'abc', files: 1, sensitive: false }
      },
      CancelOperation: async () => undefined,
    }
    Object.defineProperty(window, 'go', { value: { main: { App: app } } })
    Object.defineProperty(window, 'runtime', { value: runtime })
    window.confirm = () => true
  })
}

test('scan progress reads the Go event field names', async ({ page }) => {
  await installBridgeMock(page)
  await page.goto('/')
  await page.getByRole('button', { name: /Scan this PC/ }).click()
  await expect(page.getByRole('status')).toContainText('Scan running')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('System overview')
})

test('inventory reads the Go JSON field names for developer data', async ({ page }) => {
  await installBridgeMock(page)
  await page.goto('/')
  await page.getByRole('button', { name: /Scan this PC/ }).click()
  await page.getByRole('button', { name: /Review inventory/ }).click()
  await expect(page.getByText('Git', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Continue →' }).first().click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Developer tools')
  await expect(page.getByText('Node')).toBeVisible()
  await expect(page.getByText('work/project')).toBeVisible()
  await expect(page.getByText('Fixture diagnostic')).toBeVisible()
})

test('developer tools and repositories are explicitly selected for export', async ({ page }) => {
  await installBridgeMock(page)
  await page.goto('/')
  await page.getByRole('button', { name: /Scan this PC/ }).click()
  await page.getByRole('button', { name: /Review inventory/ }).click()
  await page.getByRole('button', { name: 'Continue →' }).first().click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Developer tools')
  await page.getByRole('checkbox', { name: 'Include runtime Node' }).uncheck()
  await page.getByRole('checkbox', { name: 'Include repository work/project' }).check()
  await page.getByRole('button', { name: /Choose what to back up/ }).click()
  await page.getByLabel('Selected paths').fill('Documents/notes.txt')
  await page.getByRole('button', { name: /Create and verify bundle/ }).click()
  const args = await page.evaluate(() => JSON.parse(localStorage.getItem('lastExportArgs') || '[]'))
  expect(args[4]).toEqual([])
  expect(args[5]).toEqual(['https://example.test/project.git\u0000work/project'])
})

test('keyboard reaches and announces all ten workflow screens', async ({ page }) => {
  await installBridgeMock(page)
  await page.goto('/')
  const heading = page.getByRole('heading', { level: 1 })
  const nav = page.getByRole('navigation', { name: 'Migration steps' })
  const items = nav.getByRole('button')

  await expect(heading).toHaveText('Welcome')
  await expect(heading).toBeFocused()
  await expect(nav).toBeVisible()

  for (let i = steps.length - 1; i >= 0; i--) {
    for (let tab = 0; tab < steps.length - i; tab++) await page.keyboard.press('Shift+Tab')
    await expect(items.nth(i)).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(items.nth(i)).toHaveAttribute('aria-current', 'step')
    await expect(heading).toHaveText(steps[i])
    await expect(heading).toBeFocused()
  }
})

test('target-side restore and separately approved vault import are reachable', async ({ page }) => {
  await installBridgeMock(page)
  await page.goto('/')
  await page.getByRole('button', { name: 'I already have a bundle' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Linux target')
  await page.getByRole('button', { name: 'ubuntu', exact: true }).click()
  await page.getByRole('button', { name: /Build restore plan/ }).click()
  await page.getByRole('button', { name: /Continue/ }).last().click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Compatibility plan')
  await page.getByRole('button', { name: 'Review and approve restore' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Summary')
  await expect(page.getByText('completed installed')).toBeVisible()
  await page.getByLabel('Vault passphrase').fill('test passphrase')
  await page.getByRole('button', { name: 'Decrypt and restore vault' }).click()
  await expect(page.getByText('.ssh/id_ed25519')).toBeVisible()
  await expect(page.getByText('completed · restored')).toBeVisible()
})
