import { test, expect } from '@playwright/test';

test.use({ storageState: { cookies: [], origins: [] } });

test('requests a recovery link without revealing account existence', async ({ page }) => {
  await page.route('**/api/v1/auth/reset-password', (route) =>
    route.fulfill({ json: { message: 'If the email exists, a password reset link has been sent' } })
  );
  await page.goto('/login');
  await page.getByRole('link', { name: /password help/i }).click();
  await expect(page).toHaveURL(/\/forgot-password$/);
  await page.getByLabel('Email address', { exact: true }).fill('unknown@example.test');
  await page.getByRole('button', { name: 'Send reset link', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('If an active account exists');
  await expect(page.getByRole('link', { name: 'Back to sign in' })).toBeVisible();
});

test('resets from a one-time link and removes the token from the address bar', async ({ page }) => {
  let submitted: unknown;
  await page.route('**/api/v1/auth/confirm-reset-password', async (route) => {
    submitted = route.request().postDataJSON();
    await route.fulfill({ json: { message: 'Password reset successfully' } });
  });
  await page.goto('/reset-password?token=browser-test-token');
  await expect(page).toHaveURL(/\/reset-password$/);
  await page.getByLabel('New password', { exact: true }).fill('ValidPass123!');
  await page.getByLabel('Confirm new password', { exact: true }).fill('ValidPass123!');
  await page.getByRole('button', { name: 'Reset password', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('Your password has been reset');
  expect(submitted).toEqual({ token: 'browser-test-token', new_password: 'ValidPass123!' });
});

test('offers a replacement link when the token is missing', async ({ page }) => {
  await page.goto('/reset-password');
  await expect(page.getByRole('alert')).toContainText('missing, invalid or expired');
  await expect(page.getByRole('link', { name: 'Request a new link' })).toBeVisible();
  await expect(page.locator('form')).toHaveCount(0);
});

test('does not send reset-page URLs in asset referrer headers', async ({ page }) => {
  let referer: string | undefined;
  await page.route('**/assets/referrer-check.png', async (route) => {
    referer = route.request().headers()['referer'];
    await route.fulfill({
      contentType: 'image/png',
      body: Buffer.from(
        'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a9ZkAAAAASUVORK5CYII=',
        'base64'
      ),
    });
  });
  await page.goto('/reset-password?token=referrer-sensitive-test');
  await expect(page.getByLabel('New password', { exact: true })).toBeVisible();
  await page.evaluate(
    () =>
      new Promise<void>((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve();
        image.onerror = () => reject(new Error('Referrer test image failed to load'));
        image.src = '/assets/referrer-check.png';
        document.body.appendChild(image);
      })
  );
  expect(referer).toBeUndefined();
});
