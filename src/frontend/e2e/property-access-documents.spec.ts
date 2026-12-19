import { test, expect } from '@playwright/test';

test.use({ storageState: 'e2e/.auth/user.json' });

test('an admin assigns and removes a property manager', async ({ page }) => {
  await page.goto('/properties/1');
  const panel = page.locator('app-property-managers');
  const manager = panel.locator('.manager').filter({ hasText: 'propmanager@test.com' });
  await expect(manager).toBeVisible();
  await manager.getByRole('button', { name: /^Assign/ }).click();
  await expect(manager.getByRole('button', { name: /^Remove access/ })).toBeVisible();
  await manager.getByRole('button', { name: /^Remove access/ }).click();
  await expect(manager.getByRole('button', { name: /^Assign/ })).toBeVisible();
});

test('uploads, previews, downloads and deletes a property document', async ({ page }) => {
  await page.goto('/properties/1');
  const panel = page.locator('app-attachment-list');
  await panel.getByRole('button', { name: 'Upload document', exact: true }).click();
  const dialog = page.getByRole('dialog');
  const fileName = `verification-${Date.now()}.png`;
  const bytes = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a9ZkAAAAASUVORK5CYII=',
    'base64'
  );
  await dialog
    .locator('input[type="file"]')
    .setInputFiles({ name: fileName, mimeType: 'image/png', buffer: bytes });
  await dialog.getByRole('button', { name: 'Upload document', exact: true }).click();
  await expect(dialog).toBeHidden();
  const row = panel.getByRole('row').filter({ hasText: fileName });
  await expect(row).toBeVisible();
  const listBounds = await panel.boundingBox();
  const statsBounds = await page.locator('.stats-grid').boundingBox();
  expect(listBounds).not.toBeNull();
  expect(statsBounds).not.toBeNull();
  expect(listBounds!.y + listBounds!.height).toBeLessThanOrEqual(statsBounds!.y);

  await row.getByRole('button').click();
  await page.getByRole('menuitem', { name: /view/i }).click();
  const image = page.getByRole('dialog').getByRole('img', { name: fileName });
  await expect(image).toBeVisible();
  // This also verifies the browser CSP permits our local blob image preview.
  await expect
    .poll(() => image.evaluate((element: HTMLImageElement) => element.naturalWidth))
    .toBe(1);
  await page.getByRole('button', { name: 'Close', exact: true }).click();
  await row.getByRole('button').click();
  const downloaded = page.waitForEvent('download');
  await page.getByRole('menuitem', { name: /download/i }).click();
  expect((await downloaded).suggestedFilename()).toBe(fileName);
  await row.getByRole('button').click();
  await page.getByRole('menuitem', { name: /delete/i }).click();
  await expect(row).toBeHidden();
  // Deletion supports undo, so wait for the server-side delete before reloading.
  await page.waitForResponse(
    (response) =>
      response.url().includes('/attachments/') &&
      response.request().method() === 'DELETE' &&
      response.ok()
  );
  await page.reload();
  await expect(panel.getByRole('row').filter({ hasText: fileName })).toHaveCount(0);
});
