import { expect, navTo, openAccount, test } from "./fixtures";

test("browse the library and create an exercise of your own", async ({ page, account: _, phone }) => {
  await navTo(page, "Exercises");
  await page.getByRole("searchbox", { name: "Search exercises" }).fill("Barbell Squat");
  await page.getByRole("link", { name: /^Barbell Squat Quadriceps/ }).click();
  await expect(page.getByRole("heading", { name: "Barbell Squat" })).toBeVisible();
  // The Summary tab on phones; from lg the details show beside the chart, no tabs.
  await expect(phone ? page.getByRole("tabpanel", { name: "Summary" }) : page.getByRole("main")).toContainText("Quadriceps");
  if (!phone) await expect(page.getByRole("tablist")).toHaveCount(0);
  await page.getByRole("main").getByRole("link", { name: "Exercises", exact: true }).click();

  await page.getByRole("button", { name: "New exercise" }).click();
  const form = page.getByRole("dialog", { name: "New exercise" });
  await form.getByLabel("Name").fill("Landmine Press");
  await form.getByRole("button", { name: "Create" }).click();
  await expect(form).toBeHidden();
  await expect(page.getByRole("heading", { name: "Landmine Press" })).toBeVisible();
  await expect(page.getByRole("main")).toContainText("Custom");

  await page.getByRole("main").getByRole("link", { name: "Exercises", exact: true }).click();
  await page.getByRole("searchbox", { name: "Search exercises" }).fill("Landmine");
  await expect(page.getByRole("link", { name: /^Landmine Press/ })).toBeVisible();
});

test("in French, the library shows and finds French names", async ({ page, account: _ }) => {
  await openAccount(page);
  await page.getByRole("radio", { name: "Français" }).click();
  await navTo(page, "Exercices", "Principal");
  const search = page.getByRole("searchbox", { name: "Rechercher un exercice" });
  await search.fill("souleve terre");
  await expect(page.getByRole("link", { name: /^Soulevé de terre à la barre/ })).toBeVisible();
  // The English name still finds it.
  await search.fill("barbell deadlift");
  await page.getByRole("link", { name: /^Soulevé de terre à la barre/ }).click();
  await expect(page.getByRole("heading", { name: "Soulevé de terre à la barre" })).toBeVisible();
});
