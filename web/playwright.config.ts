import { defineConfig } from "@playwright/test";

// The tests need PostgreSQL (DATABASE_URL), psql and a built client: see `make test-e2e`.
export default defineConfig({
  testDir: "e2e",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  // Every worker has its own server and database, see e2e/environment.ts. The machines of CI have few processors
  globalSetup: "./e2e/environment.ts",
  fullyParallel: true,
  workers: process.env.CI ? 1 : 6,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  // "github" shows failed tests in the pull request, also those that passed at the second attempt
  reporter: process.env.CI ? [["list"], ["github"], ["html", { open: "never" }]] : "list",
  // Requests of a page with a service worker cannot always be replaced by a test
  use: {
    locale: "en-US",
    // The records of passed tests stay on the disk until the worker ends, and a runner of CI has little space
    trace: process.env.CI ? "on-first-retry" : "retain-on-failure",
    serviceWorkers: "block",
  },
  // WebKit is the engine of Safari, and of every browser on an iPhone
  projects: [
    { name: "chromium", use: { browserName: "chromium" } },
    { name: "webkit", use: { browserName: "webkit" } },
  ],
});
