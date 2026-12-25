import { createServer } from "node:http";

import { toNodeHandler } from "better-auth/node";

import { auth, pool } from "./auth.js";
import { config } from "./config.js";
import { handlePage } from "./page.js";

const handleAuth = toNodeHandler(auth);

const server = createServer((req, res) => {
  const path = (req.url ?? "/").split("?")[0] ?? "/";

  if (path.startsWith("/api/auth/")) {
    handleAuth(req, res).catch((error: unknown) => {
      console.error("auth handler failed", error);
      if (!res.headersSent) {
        res.writeHead(500);
      }
      res.end();
    });
    return;
  }

  if (handlePage(path, res)) {
    return;
  }

  res.writeHead(path === "/health" ? 200 : 404, { "Content-Type": "application/json" });
  res.end(JSON.stringify({ status: path === "/health" ? "ok" : "not found" }));
});

server.listen(config.port, () => {
  console.log(`auth is listening on ${config.baseURL}`);
});

for (const signal of ["SIGINT", "SIGTERM"] as const) {
  process.once(signal, () => {
    server.close(() => void pool.end());
    server.closeIdleConnections();
  });
}
