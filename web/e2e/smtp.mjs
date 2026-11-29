// A fake SMTP server for the UI tests: each email the app sends is written to e2e-mail/<recipient>.eml (the latest
// one per address), where e2e/mail.ts reads it. Clear text, no sign-in: just enough SMTP for kipitfit's client.
import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";

const dir = "e2e-mail";
rmSync(dir, { recursive: true, force: true });
mkdirSync(dir);

createServer((socket) => {
  const say = (line) => socket.write(line + "\r\n");
  let buf = "";
  let to = [];
  let data = null; // the message while DATA is under way
  say("220 e2e");
  socket.on("data", (chunk) => {
    buf += chunk.toString("utf8");
    let i;
    while ((i = buf.indexOf("\r\n")) >= 0) {
      const line = buf.slice(0, i);
      buf = buf.slice(i + 2);
      if (data !== null) {
        if (line === ".") {
          for (const rcpt of to) writeFileSync(`${dir}/${rcpt}.eml`, data);
          data = null;
          to = [];
          say("250 queued");
        } else data += line.replace(/^\./, "") + "\n";
        continue;
      }
      const cmd = line.split(" ")[0].toUpperCase();
      if (cmd === "EHLO" || cmd === "HELO") say("250 e2e");
      else if (cmd === "MAIL") say("250 ok");
      else if (cmd === "RCPT") {
        to.push(/<([^>]+)>/.exec(line)?.[1] ?? "unknown");
        say("250 ok");
      } else if (cmd === "DATA") {
        data = "";
        say("354 go on");
      } else if (cmd === "QUIT") {
        say("221 bye");
        socket.end();
      } else say("250 ok");
    }
  });
}).listen(Number(process.argv[2]), "127.0.0.1");
