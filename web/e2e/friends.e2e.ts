import { addExercise, expect, tab, test } from "./fixtures";

test("friends see each other's workouts once a request is accepted", async ({ page, account: _, friend: bo }) => {
  // Ana logs a workout; by default her friends see it.
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("100");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  const finish = page.getByRole("dialog", { name: "Finish workout" });
  await finish.getByLabel("Title").fill("Ana's squats");
  await expect(finish.getByRole("radio", { name: "Friends" })).toBeChecked();
  await finish.getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();

  // She sends Bo her profile link.
  await tab(page, "Me").click();
  await page.getByRole("link", { name: /^Friends/ }).click();
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();

  // Bo pastes it and asks.
  await tab(bo, "Me").click();
  await bo.getByRole("link", { name: /^Friends/ }).click();
  await bo.getByLabel("Profile link or ID").fill(link);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent" })).toContainText("Ana");
  // Not friends yet: nothing of Ana's shows.
  await bo.goto(new URL(link).pathname);
  await expect(bo.getByRole("heading", { name: "Ana", level: 1 })).toBeVisible();
  await expect(bo.getByText("Ana shares workouts with friends only.")).toBeVisible();

  // Ana accepts.
  await page.reload();
  await page.getByRole("list", { name: "Requests" }).getByRole("button", { name: "Accept" }).click();
  await expect(page.getByRole("list", { name: "1 friend" })).toContainText("Bo");

  // Now Bo sees her workout on her profile, and in his feed, read-only.
  await bo.reload();
  await expect(bo.getByRole("link", { name: /^Ana's squats/ })).toBeVisible();
  await tab(bo, "Feed").click();
  const card = bo.getByRole("link", { name: /^Ana .*Ana's squats/ });
  await expect(card).toContainText("Barbell Squat · 1 set");
  await card.click();
  await expect(bo.getByRole("heading", { name: "Ana's squats", level: 1 })).toBeVisible();
  await expect(bo.getByRole("main").getByRole("link", { name: "Ana", exact: true })).toBeVisible();
  await expect(bo.getByRole("listitem").filter({ hasText: "100 kg × 5" })).toBeVisible();
  await expect(bo.getByRole("button", { name: "Edit" })).toHaveCount(0);
  await expect(bo.getByRole("button", { name: "Delete" })).toHaveCount(0);

  // He cheers and comments.
  await bo.getByRole("button", { name: "0 kudos" }).click();
  await expect(bo.getByRole("button", { name: "1 kudos" })).toHaveAttribute("aria-pressed", "true");
  await bo.getByLabel("Add a comment").fill("Deep squats!");
  await bo.getByRole("button", { name: "Post" }).click();
  await expect(bo.getByRole("list", { name: "Comments" })).toContainText("Bo");
  await expect(bo.getByLabel("Add a comment")).toHaveValue("");
  await tab(bo, "Feed").click();
  await expect(bo.getByRole("link", { name: "1 comment" })).toBeVisible();

  // Ana sees both on her workout, and may delete his comment.
  await tab(page, "Workout").click();
  await page.getByRole("link", { name: /^History/ }).click();
  await page.getByRole("link", { name: /^Ana's squats/ }).click();
  await expect(page.getByRole("button", { name: "1 kudos" })).toHaveAttribute("aria-pressed", "false");
  const comments = page.getByRole("list", { name: "Comments" });
  await expect(comments).toContainText("Deep squats!");
  await comments.getByRole("button", { name: "Delete comment" }).click();
  await expect(page.getByText("No comments yet.")).toBeVisible();
});

test("a workout can be kept private, and the profile's choice is remembered", async ({ page, account: _ }) => {
  await tab(page, "Me").click();
  await page.getByRole("radio", { name: "Everyone" }).click();
  await expect(page.getByText("Anyone with a link to your profile or a workout sees it.")).toBeVisible();
  await page.reload();
  await expect(page.getByRole("radio", { name: "Everyone" })).toBeChecked();

  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("60");
  await page.getByLabel("Reps, set 1").fill("5");
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  const finish = page.getByRole("dialog", { name: "Finish workout" });
  await expect(finish.getByRole("radio", { name: "Everyone" })).toBeChecked();
  await finish.getByRole("radio", { name: "Only me" }).click();
  await expect(finish.getByText("Only you see this workout.")).toBeVisible();
  const saved = page.waitForResponse((r) => r.request().method() === "PUT" && r.url().includes("/api/workouts/"));
  await finish.getByRole("button", { name: "Save workout" }).click();
  expect((await saved).request().postDataJSON().visibility).toBe("private");
});
