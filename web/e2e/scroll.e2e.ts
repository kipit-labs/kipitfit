import type { Page } from "@playwright/test";

import { expect, navTo, tab, test } from "./fixtures";

const y = (page: Page) => page.evaluate(() => Math.round(scrollY));
const rows = (page: Page) => page.getByRole("main").getByRole("listitem").getByRole("link");

/** Scrolls the exercises, loaded as one goes, to the nth; returns the position. */
async function scrollToRow(page: Page, n: number): Promise<number> {
  await expect(async () => {
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
    expect(await rows(page).count()).toBeGreaterThan(n);
  }).toPass();
  await rows(page).nth(n).scrollIntoViewIfNeeded();
  return y(page);
}

test("a new page opens at its top, back and forward return to where one was", async ({ page, account: _ }) => {
  await navTo(page, "Exercises");
  const at = await scrollToRow(page, 120);
  expect(at).toBeGreaterThan(2000);
  await tab(page, "Settings").click();
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeFocused();
  expect(await y(page)).toBe(0);
  await page.evaluate(() => scrollTo(0, 300));
  await page.goBack();
  await expect.poll(() => y(page)).toBe(at);
  await page.goForward();
  await expect.poll(() => y(page)).toBe(300);
});

test("a filter leaves the page where it is", async ({ page, account: _ }) => {
  await navTo(page, "Exercises");
  const at = await scrollToRow(page, 25);
  await page.getByRole("combobox", { name: "Equipment" }).click();
  await page.getByRole("option", { name: "Barbell", exact: true }).click();
  await expect(page).toHaveURL(/equipment=barbell/);
  await expect(rows(page).first()).toContainText("Barbell");
  expect(await y(page)).toBe(at);
});
