import { createServer, type Server } from "node:net";
import { test } from "@playwright/test";
import { mailPort } from "./environment";

/** A mail server that only remembers the letters. The server of this worker sends them here, see test.ts. */
export class Mailbox {
  private readonly letters: { to: string; text: string }[] = [];

  private constructor(private readonly server: Server) {}

  static async open(): Promise<Mailbox> {
    const server = createServer();
    const box = new Mailbox(server);
    server.on("connection", (socket) => {
      let input = "";
      let to = "";
      let inData = false;
      socket.write("220 test\r\n");
      socket.on("data", (chunk) => {
        input += chunk.toString();
        for (;;) {
          const end = input.indexOf(inData ? "\r\n.\r\n" : "\r\n");
          if (end < 0) return;
          const line = input.slice(0, end);
          input = input.slice(end + (inData ? 5 : 2));
          if (inData) {
            const body = line.slice(line.indexOf("\r\n\r\n"));
            box.letters.push({ to, text: Buffer.from(body, "base64").toString() });
            inData = false;
          } else if (line === "DATA") {
            inData = true;
            socket.write("354 go on\r\n");
            continue;
          }
          to = /^RCPT TO:<(.+)>/.exec(line)?.[1] ?? to;
          socket.write("250 ok\r\n");
        }
      });
      socket.on("error", () => {}); // the client may close the connection first
    });
    await new Promise<void>((resolve, reject) => {
      server.once("error", reject);
      server.listen(mailPort(test.info().parallelIndex), "127.0.0.1", resolve);
    });
    return box;
  }

  /** The text of the only letter to the address, or "" if there is none yet. */
  textTo(address: string): string {
    const found = this.letters.filter((letter) => letter.to === address);
    if (found.length > 1) throw new Error(`${found.length} letters to ${address}`);
    return found[0]?.text ?? "";
  }

  close(): void {
    this.server.close();
  }
}
