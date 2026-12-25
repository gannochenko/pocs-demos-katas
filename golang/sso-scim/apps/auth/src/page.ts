import { readFileSync } from "node:fs";
import type { ServerResponse } from "node:http";

import { config } from "./config.js";

const files: Record<string, { name: string; type: string }> = {
  "/": { name: "index.html", type: "text/html; charset=utf-8" },
  "/app.js": { name: "app.js", type: "text/javascript; charset=utf-8" },
  "/style.css": { name: "style.css", type: "text/css; charset=utf-8" },
};

// the page handles tokens, so it may run only our own code and talk only to us and the API
const csp = [
  "default-src 'none'",
  "img-src data:",
  "script-src 'self'",
  "style-src 'self'",
  `connect-src 'self' ${new URL(config.apiURL).origin}`,
  "base-uri 'none'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join("; ");

// Serves the demo page. Returns false if the path is not a part of it.
export function handlePage(path: string, res: ServerResponse): boolean {
  if (path === "/config.json") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({ apiURL: config.apiURL }));
    return true;
  }

  const file = files[path];
  if (!file) {
    return false;
  }

  // read every time: edit a file, refresh the browser
  const body = readFileSync(new URL(`../public/${file.name}`, import.meta.url));
  res.writeHead(200, {
    "Content-Type": file.type,
    "Content-Security-Policy": csp,
    "Cache-Control": "no-store",
    "X-Content-Type-Options": "nosniff",
  });
  res.end(body);
  return true;
}
