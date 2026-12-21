// The home page's only script, run before its first paint.
// The app's theme choice (next-themes' key), else the system's.
try {
  const t = localStorage.getItem("theme");
  if (t === "dark" || ((!t || t === "system") && matchMedia("(prefers-color-scheme: dark)").matches))
    document.documentElement.classList.add("dark");
} catch {}
// Back to a kept copy of this page, maybe signed in since: ask the server again, which then sends the app.
addEventListener("pageshow", (e) => {
  if (e.persisted || performance.getEntriesByType("navigation")[0]?.type === "back_forward") location.reload();
});
