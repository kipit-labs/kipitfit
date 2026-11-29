import { expect, tab, test } from "./fixtures";

test("browse the library and create an exercise of your own", async ({ page, account: _ }) => {
  await page.getByRole("link", { name: /^Exercise library/ }).click();
  await page.getByRole("searchbox", { name: "Search exercises" }).fill("Barbell Squat");
  await page.getByRole("link", { name: /^Barbell Squat Quadriceps/ }).click();
  await expect(page.getByRole("heading", { name: "Barbell Squat" })).toBeVisible();
  await expect(page.getByRole("tabpanel", { name: "Summary" })).toContainText("Quadriceps");
  await page.getByRole("button", { name: "Exercises" }).click();

  await page.getByRole("button", { name: "New exercise" }).click();
  const form = page.getByRole("dialog", { name: "New exercise" });
  await form.getByLabel("Name").fill("Landmine Press");
  await form.getByRole("button", { name: "Create" }).click();
  await expect(form).toBeHidden();
  await expect(page.getByRole("heading", { name: "Landmine Press" })).toBeVisible();
  await expect(page.getByRole("main")).toContainText("Custom");

  await page.getByRole("button", { name: "Exercises" }).click();
  await page.getByRole("searchbox", { name: "Search exercises" }).fill("Landmine");
  await expect(page.getByRole("link", { name: /^Landmine Press/ })).toBeVisible();
});

test("in French, the library shows and finds French names", async ({ page, account: _ }) => {
  await tab(page, "Me").click();
  await page.getByRole("radio", { name: "Français" }).click();
  await page.getByRole("navigation").getByRole("link", { name: "Séance", exact: true }).click();
  await page.getByRole("link", { name: /^Bibliothèque d'exercices/ }).click();
  const search = page.getByRole("searchbox", { name: "Rechercher un exercice" });
  await search.fill("souleve terre");
  await expect(page.getByRole("link", { name: /^Soulevé de terre à la barre/ })).toBeVisible();
  // The English name still finds it.
  await search.fill("barbell deadlift");
  await page.getByRole("link", { name: /^Soulevé de terre à la barre/ }).click();
  await expect(page.getByRole("heading", { name: "Soulevé de terre à la barre" })).toBeVisible();
});
