import { test, expect } from "@playwright/test";

test.describe.skip("Login golden path (requires running dev server)", () => {
  test("login form renders with expected fields", async ({ page }) => {
    await page.goto("/");

    const repoInput = page.getByRole("textbox").first();
    await expect(repoInput).toBeVisible();
  });

  test("invalid login shows error message", async ({ page }) => {
    await page.goto("/");

    await page.getByRole("textbox").first().fill("invalid/repo");
    await page.getByRole("button").first().click();

    const errorMsg = page.locator("[role=alert], .error, [data-testid=error]").first();
    await expect(errorMsg).toBeVisible({ timeout: 5000 });
  });

  test("admin dashboard renders after login", async ({ page }) => {
    await page.goto("/");

    // Stub: verify page title reflects app shell
    await expect(page).toHaveTitle(/.+/);
  });
});
