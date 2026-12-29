import { execFile } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { promisify } from "node:util";
import type { FullConfig } from "@playwright/test";

const execute = promisify(execFile);

/** The error of execFile has the whole command, with the password of the database. */
async function run(command: string, args: string[]): Promise<void> {
  await execute(command, args, { cwd: ROOT }).catch((err: { stderr?: string; code?: string }) => {
    throw new Error(`${command}: ${err.stderr || err.code}`);
  });
}

export const ROOT = resolve(import.meta.dirname, "../..");

const DATABASE_URL = process.env.DATABASE_URL || "postgres://postgres:postgres@localhost:5432/cardgame?sslmode=disable";

/**
 * Players of parallel tests would be matched with each other, so every worker has its own server, database
 * and ports. The number of a worker is less than the number of workers, also after one is replaced.
 */
export const gamePort = (worker: number) => 18080 + worker;
export const mailPort = (worker: number) => 18180 + worker;

function withDatabase(name: string): string {
  const url = new URL(DATABASE_URL);
  url.pathname = `/${name}`;
  return url.href;
}

/** The databases of the tests are next to the one of DATABASE_URL, which is not changed. */
const databaseName = (suffix: string | number) => `${new URL(DATABASE_URL).pathname.slice(1)}_e2e_${suffix}`;

export const databaseURL = (worker: number) => withDatabase(databaseName(worker));

/** The path of the built server, for the workers. */
export const SERVER_VARIABLE = "E2E_SERVER";

async function sql(...commands: string[]): Promise<void> {
  const args = commands.flatMap((command) => ["-c", command]);
  await run("psql", [withDatabase("postgres"), "-qX", "-v", "ON_ERROR_STOP=1", ...args]);
}

async function checkPort(port: number): Promise<void> {
  const server = createServer();
  await new Promise<void>((done, reject) => {
    server.once("error", (err) => reject(new Error(`Port ${port} is taken, maybe by other browser tests: ${err.message}`)));
    server.listen(port, "127.0.0.1", done);
  });
  await new Promise((done) => server.close(done));
}

/** Builds the server and makes an empty database for each worker. Returns what removes them after the tests. */
export default async function setup(config: FullConfig): Promise<() => Promise<void>> {
  const workers = Array.from({ length: config.workers }, (_, worker) => worker);
  // Before the databases are dropped: other tests may be using them
  for (const worker of workers) {
    await checkPort(gamePort(worker));
    await checkPort(mailPort(worker));
  }

  const template = databaseName("template");
  // Not WITH (FORCE): it fails if autovacuum is at work there and the user is not a superuser. DROP itself stops autovacuum
  const drop = [template, ...workers.map(databaseName)].map((name) => `DROP DATABASE IF EXISTS "${name}"`);
  const directory = await mkdtemp(join(tmpdir(), "cards-e2e-"));
  const cleanUp = async () => {
    await sql(...drop);
    await rm(directory, { recursive: true, force: true });
  };
  try {
    const server = join(directory, "server");
    const migrate = async () => {
      await sql(...drop, `CREATE DATABASE "${template}"`);
      await run("make", ["migrate", `DATABASE_URL=${withDatabase(template)}`]);
      await sql(...workers.map((worker) => `CREATE DATABASE "${databaseName(worker)}" TEMPLATE "${template}"`));
    };
    const results = await Promise.allSettled([run("go", ["build", "-o", server, "./cmd/server"]), migrate()]);
    for (const result of results) if (result.status === "rejected") throw result.reason;
    process.env[SERVER_VARIABLE] = server;
  } catch (err) {
    await cleanUp().catch(() => {}); // the first error says more
    throw err;
  }
  return cleanUp;
}
