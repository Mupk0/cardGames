import { createServer, request, type IncomingMessage } from "node:http";
import type { AddressInfo } from "node:net";

export interface Site {
  url: string;
  close(): void;
}

/** A site that has the game under a path, like nginx with deploy/nginx/cardsgo-path.conf. The rest of it is 404. */
export async function openSite(path: string, game: string): Promise<Site> {
  // The server accepts only its own origin, and the port of this site is not known in advance
  const forward = (req: IncomingMessage) =>
    request(game + (req.url ?? "").slice(path.length), {
      method: req.method,
      headers: { ...req.headers, ...(req.headers.origin && { origin: game }) },
    });
  const server = createServer((req, res) => {
    if (!req.url?.startsWith(`${path}/`)) {
      res.writeHead(404).end();
      return;
    }
    const upstream = forward(req);
    upstream.on("response", (answer) => {
      const cookies = answer.headers["set-cookie"]?.map((c) => c.replace("Path=/api", `Path=${path}/api`));
      res.writeHead(answer.statusCode ?? 502, { ...answer.headers, ...(cookies && { "set-cookie": cookies }) });
      answer.pipe(res);
    });
    upstream.on("error", () => res.destroy());
    req.pipe(upstream);
  });
  server.on("upgrade", (req, socket) => {
    const upstream = forward(req);
    upstream.on("upgrade", (answer, target) => {
      const headers = Object.entries(answer.headers).map(([name, value]) => `${name}: ${value}\r\n`);
      socket.write(`HTTP/1.1 101 Switching Protocols\r\n${headers.join("")}\r\n`);
      target.pipe(socket).pipe(target);
      target.on("error", () => socket.destroy());
    });
    socket.on("error", () => upstream.destroy());
    upstream.on("response", () => socket.destroy());
    upstream.on("error", () => socket.destroy());
    upstream.end();
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  return {
    url: `http://127.0.0.1:${(server.address() as AddressInfo).port}${path}/`,
    close() {
      server.close();
      server.closeAllConnections();
    },
  };
}
