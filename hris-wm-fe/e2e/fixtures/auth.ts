import { test as base, expect, type Page } from "@playwright/test";

export type RoleAccount = { email: string; password: string };
export const accounts = {
  employee: { email: process.env.E2E_EMPLOYEE_EMAIL ?? "employee@example.com", password: process.env.E2E_EMPLOYEE_PASSWORD ?? "password" },
  hr: { email: process.env.E2E_HR_EMAIL ?? "hr@example.com", password: process.env.E2E_HR_PASSWORD ?? "password" },
} satisfies Record<string, RoleAccount>;

export async function login(page: Page, account: RoleAccount) {
  await page.goto("/login");
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(account.password);
  await page.getByRole("button", { name: /masuk/i }).click();
  await page.waitForURL(/\/home/);
}

export const test = base.extend<{ loginAs: (role: keyof typeof accounts) => Promise<void> }>({
  loginAs: async ({ page }, use) => use(async (role) => login(page, accounts[role])),
});
export { expect };
