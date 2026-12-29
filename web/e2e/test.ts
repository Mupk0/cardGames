import { spawn } from "node:child_process";
import { once } from "node:events";
import { mkdirSync, openSync, closeSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test as base } from "@playwright/test";
import { databaseURL, gamePort, mailPort, ROOT, SERVER_VARIABLE } from "./environment";

/** The tests of the game: each worker plays on its own server. */
export const test = base.extend<object, { gameURL: string }>({
  gameURL: [
    // eslint-disable-next-line no-empty-pattern -- Playwright wants a pattern here
    async ({}, use, { parallelIndex: worker, project }) => {
      const url = `http://127.0.0.1:${gamePort(worker)}`;
      mkdirSync(project.outputDir, { recursive: true });
      const log = join(project.outputDir, `server-${worker}.log`);
      const output = openSync(log, "a");
      const server = spawn(process.env[SERVER_VARIABLE] ?? "", {
        cwd: ROOT,
        stdio: ["ignore", output, output],
        env: {
          ...process.env,
          DATABASE_URL: databaseURL(worker),
          DB_MAX_OPEN_CONNS: "10", // PostgreSQL allows 100 for all the workers together
          HTTP_ADDR: `127.0.0.1:${gamePort(worker)}`,
          ALLOWED_ORIGINS: url,
          SMTP_ADDR: `127.0.0.1:${mailPort(worker)}`,
          MAIL_FROM: "game@example.com",
          BOT_OFFER_DELAY: "5",
          TRUST_PROXY: "1", // every player has their own address, see players.ts
        },
      });
      closeSync(output);
      const exit = once(server, "exit"); // rejects if the server cannot be started
      let stopped = false;
      exit.then(
        () => (stopped = true),
        () => (stopped = true),
      );
      try {
        while (!(await fetch(`${url}/health`).then((r) => r.ok, () => false))) {
          if (stopped) throw new Error(`The server did not start:\n${readFileSync(log, "utf8").slice(-3000)}`);
          await new Promise((done) => setTimeout(done, 100));
        }
        await use(url);
      } finally {
        server.kill();
        await exit.catch(() => {});
      }
    },
    { scope: "worker", timeout: 30_000 },
  ],
  baseURL: ({ gameURL }, use) => use(gameURL),
});
