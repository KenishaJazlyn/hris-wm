import { test, expect } from "../fixtures/auth";

test.describe("Module IDP · approval workflow", () => {
  test("employee can submit IDP and reviewer can approve it", async ({ page, loginAs }) => {
    await loginAs("employee");
    await page.goto("/services/idp");
    await page.getByLabel("Nama training").fill(`E2E Training ${Date.now()}`);
    await page.getByLabel("Provider").fill("WM Academy");
    await page.getByLabel("Tanggal training").fill("2027-01-15");
    await page.getByLabel("Biaya training").fill("1000000");
    await page.getByLabel("Transportasi").fill("100000");
    await page.getByLabel("Akomodasi").fill("200000");
    await page.getByLabel("Tujuan pengembangan").fill("Meningkatkan kemampuan kerja dan kolaborasi tim.");
    await page.getByRole("button", { name: /submit idp/i }).click();
    await expect(page.getByText("Submitted").last()).toBeVisible();
    const requestLink = page.locator("table a").first();
    await expect(requestLink).toBeVisible();
    const requestNumber = await requestLink.textContent();

    await page.context().clearCookies();
    await loginAs("hr");
    await page.goto("/services/idp");
    await expect(page.getByText(requestNumber ?? "")).toBeVisible();
    await page.getByText(requestNumber ?? "").click();
    await page.getByRole("button", { name: /start review/i }).click();
    await page.getByRole("button", { name: /^approve$/i }).click();
    await expect(page.getByText("Approved")).toBeVisible();
  });

  test("reviewer must provide a note for revision", async ({ page, loginAs }) => {
    await loginAs("hr");
    await page.goto("/services/idp");
    const link = page.locator("table a").first();
    test.skip(!(await link.count()), "Requires an existing seeded IDP request.");
    await link.click();
    await page.getByRole("button", { name: /request revision/i }).click();
    await expect(page.getByText(/catatan wajib/i)).toBeVisible();
  });
});
