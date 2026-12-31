import { addExercise, expect, mainNav, navTo, openAccount, PASSWORD, tab, test } from "./fixtures";

test("friends see each other's workouts once a request is accepted", async ({ page, account: _, friend: bo, phone }) => {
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
  await navTo(page, "Friends");
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();

  // Bo pastes it and asks.
  await navTo(bo, "Friends");
  await bo.getByLabel("Their profile link").fill(link);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent" })).toContainText("Ana");
  // Not friends yet: nothing of Ana's shows.
  await bo.goto(new URL(link).pathname);
  await expect(bo.getByRole("heading", { name: "Ana", level: 1 })).toBeVisible();
  await expect(bo.getByText("Your friend request is waiting for Ana to accept it.")).toBeVisible();

  // Ana accepts; the nav's Friends link counts the request, on phones the Feed tab it is under, for screen readers too.
  await page.reload();
  await expect(mainNav(page).getByRole("link", { name: `${phone ? "Feed" : "Friends"} (1 request)`, exact: true })).toBeVisible();
  await page.getByRole("list", { name: "Requests" }).getByRole("button", { name: "Accept" }).click();
  await expect(page.getByRole("list", { name: "1 friend" })).toContainText("Bo");

  // Now Bo sees her workout on her profile, and in his feed, read-only.
  await bo.reload();
  await expect(bo.getByRole("link", { name: /^Ana's squats/ })).toBeVisible();
  await tab(bo, "Feed").click();
  const card = bo.getByRole("link", { name: /^Ana .*Ana's squats/ });
  await expect(card).toContainText("Barbell Squat, 1 set");
  await card.click();
  await expect(bo.getByRole("heading", { name: "Ana's squats", level: 1 })).toBeVisible();
  await expect(bo.getByRole("main").getByRole("link", { name: "Ana", exact: true }).first()).toBeVisible(); // the way back, then who did it
  await expect(bo.getByRole("listitem").filter({ hasText: "100 kg × 5" })).toBeVisible();
  await expect(bo.getByRole("button", { name: "Edit" })).toHaveCount(0);
  await expect(bo.getByRole("button", { name: "Delete" })).toHaveCount(0);
  await expect(bo.getByRole("button", { name: /^Options for/ })).toHaveCount(0);

  // He cheers and comments.
  await bo.getByRole("button", { name: "0 kudos" }).click();
  await expect(bo.getByRole("button", { name: "1 kudos" })).toHaveAttribute("aria-pressed", "true");
  await bo.getByLabel("Add a comment").fill("Deep squats!");
  await bo.getByRole("button", { name: "Post" }).click();
  await expect(bo.getByRole("list", { name: "Comments" })).toContainText("Bo");
  await expect(bo.getByLabel("Add a comment")).toHaveValue("");
  await tab(bo, "Feed").click();
  await expect(bo.getByRole("link", { name: "1 comment" })).toBeVisible();

  // He wants to train it too: her workout becomes a routine of his.
  await bo.getByRole("link", { name: "1 comment" }).click();
  await bo.getByRole("button", { name: "Save as routine" }).click();
  await expect(bo.getByText("Saved as the routine “Ana's squats”")).toBeVisible();
  await expect(bo.getByLabel("Routine name")).toHaveValue("Ana's squats");
  await expect(bo.getByLabel("Weight, set 1")).toHaveValue("100");
  await tab(bo, "Workout").click();
  await expect(bo.getByRole("link", { name: /^Ana's squats/ })).toContainText("Barbell Squat");

  // Ana sees both on her workout, and may delete his comment.
  await tab(page, "History").click();
  await page.getByRole("link", { name: /^Ana's squats/ }).click();
  await expect(page.getByRole("button", { name: "1 kudos" })).toHaveAttribute("aria-pressed", "false");
  const comments = page.getByRole("list", { name: "Comments" });
  await expect(comments).toContainText("Deep squats!");
  await comments.getByRole("button", { name: "Delete comment" }).click();
  await expect(page.getByText("No comments yet.")).toBeVisible();
});

// Phones have a share sheet over https, which no test browser has here.
test("the profile link goes out through the phone's share sheet", async ({ page, account: _ }) => {
  await page.addInitScript(() => {
    navigator.share = async (data) => void (document.title = `shared ${data?.url}`);
  });
  await page.goto("/friends");
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();
  await page.getByRole("button", { name: "Share my link" }).click();
  await expect(page).toHaveTitle(`shared ${link}`);
});

// Rare and hard to undo: from the friend's page, behind a menu and a question.
test("unfriending is on the friend's page, once confirmed", async ({ page, account: _, friend: bo }) => {
  const id = async (p: typeof page) => (await (await p.request.get("/api/me")).json()).id as string;
  expect((await bo.request.put(`/api/social/friends/${await id(page)}`)).ok()).toBe(true);
  expect((await page.request.put(`/api/social/friends/${await id(bo)}`)).ok()).toBe(true);
  await page.goto("/friends");
  const friends = page.getByRole("list", { name: "1 friend" });
  await expect(friends).toContainText("Bo");
  await expect(friends.getByRole("button")).toHaveCount(0);
  await friends.getByRole("link", { name: /Bo/ }).click();
  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Unfriend" }).click();
  const confirm = page.getByRole("alertdialog", { name: "Unfriend Bo?" });
  await expect(confirm).toContainText("You'll no longer see each other's friends-only workouts.");
  await confirm.getByRole("button", { name: "Unfriend" }).click();
  await expect(page.getByRole("button", { name: "Add friend" })).toBeVisible();
  await page.goto("/friends");
  await expect(page.getByText("No friends yet.")).toBeVisible();
});

test("blocking someone ends the friendship without telling them, until unblocked", async ({ page, account: _, friend: bo }) => {
  await openAccount(page);
  await page.getByRole("radio", { name: "Everyone" }).click();
  await expect(page.getByText("Anyone with a link to your profile or a workout sees it.")).toBeVisible();
  await navTo(page, "Friends");
  const link = await page.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();
  await navTo(bo, "Friends");
  const bosLink = await bo.getByRole("main").getByText(/\/users\/[0-9A-Z]{26}$/).innerText();
  await bo.getByLabel("Their profile link").fill(link);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent" })).toContainText("Ana");
  await page.reload();
  await page.getByRole("list", { name: "Requests" }).getByRole("button", { name: "Accept" }).click();

  // From his page.
  await page.getByRole("list", { name: "1 friend" }).getByRole("link", { name: /Bo/ }).click();
  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Block" }).click();
  await expect(page.getByRole("alertdialog")).toContainText("You no longer see each other's workouts");
  await page.getByRole("alertdialog").getByRole("button", { name: "Block", exact: true }).click();
  await expect(page.getByRole("button", { name: "Unblock" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Add friend" })).toHaveCount(0);

  // To him she keeps everything private, and his request waits, for him alone to see.
  await bo.goto(new URL(link).pathname);
  await expect(bo.getByRole("heading", { name: "Ana", level: 1 })).toBeVisible();
  await expect(bo.getByText("Ana keeps their workouts private.")).toBeVisible();
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("button", { name: "Cancel request" })).toBeVisible();

  // Her friends page lists him as blocked, and his link offers to unblock.
  await navTo(page, "Friends");
  const blocked = page.getByRole("list", { name: "Blocked" });
  await expect(blocked).toContainText("Bo");
  await expect(page.getByRole("list", { name: "Requests" })).toHaveCount(0);
  await page.getByLabel("Their profile link").fill(bosLink);
  await page.getByRole("button", { name: "Unblock" }).first().click();
  await expect(page.getByRole("button", { name: "Add friend" })).toBeVisible();
  await expect(blocked).toHaveCount(0);
  await expect(page.getByRole("list", { name: "Requests" })).toHaveCount(0);
});

test("a workout can be kept private, and the profile's choice is remembered", async ({ page, account: _ }) => {
  await openAccount(page);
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

test("anyone with the link sees a public workout, signed out", async ({ page, account, guest }) => {
  await openAccount(page);
  await page.getByRole("radio", { name: "Everyone" }).click();
  await expect(page.getByText("Anyone with a link to your profile or a workout sees it.")).toBeVisible();
  await tab(page, "Workout").click();
  await page.getByRole("button", { name: "Start empty workout" }).click();
  await addExercise(page, "Barbell Squat", "Quadriceps");
  await page.getByLabel("Weight, set 1").fill("80");
  await page.getByLabel("Reps, set 1").fill("3");
  await page.getByRole("button", { name: "Set 1 done" }).click();
  await page.getByRole("button", { name: "Finish" }).click();
  const finish = page.getByRole("dialog", { name: "Finish workout" });
  await finish.getByLabel("Title").fill("Open squats");
  await finish.getByRole("button", { name: "Save workout" }).click();
  await expect(page.getByText("Workout saved")).toBeVisible();
  await tab(page, "History").click();
  await page.getByRole("link", { name: /^Open squats/ }).click();
  await expect(page.getByRole("heading", { name: "Open squats", level: 1 })).toBeVisible();

  // The link, opened signed out: the workout read-only, its preview tags for chat apps.
  await guest.goto(new URL(page.url()).pathname);
  await expect(guest.getByRole("heading", { name: "Open squats", level: 1 })).toBeVisible();
  await expect(guest.getByRole("listitem").filter({ hasText: "80 kg × 3" })).toBeVisible();
  await expect(guest.locator('meta[property="og:title"]')).toHaveAttribute("content", "Open squats");
  // Signed out, no kudos to give: the count shows once there are some.
  await expect(guest.getByRole("button", { name: "0 kudos" })).toHaveCount(0);
  await expect(guest.getByLabel("Add a comment")).toHaveCount(0);
  await expect(mainNav(guest)).toHaveCount(0);

  // Her profile shows it too, without friend buttons; signing in is one tap away.
  await guest.getByRole("main").getByRole("link", { name: "Ana", exact: true }).click();
  await expect(guest.getByRole("heading", { name: "Ana", level: 1 })).toBeVisible();
  await expect(guest.getByRole("link", { name: /^Open squats/ })).toBeVisible();
  await expect(guest.getByRole("button", { name: "Add friend" })).toHaveCount(0);
  // Signing in brings her back to the page the link opened.
  await guest.getByRole("link", { name: "Sign in", exact: true }).click();
  await guest.getByLabel("Email").fill(account.email);
  await guest.getByLabel("Password").fill(PASSWORD);
  await guest.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(guest.getByRole("heading", { name: "Ana", level: 1 })).toBeVisible();
  await expect(guest.getByText("This is you.")).toBeVisible();
});
