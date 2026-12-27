// Runs before the page is drawn, or a page with another theme would flash first. The rest is in src/js/theme.ts.
// A separate file: the Content Security Policy forbids scripts inside the page.
{
  const saved = localStorage.getItem("cardsgo_theme");
  const light = saved === "light" || (saved === "system" && matchMedia("(prefers-color-scheme: light)").matches);
  document.documentElement.dataset.theme = light ? "light" : "dark";
}
