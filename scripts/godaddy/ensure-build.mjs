import { existsSync, statSync } from "node:fs";
// The preview runner may pass development mode into a production build.
if (!process.argv[2]) {
  const id = ".next/BUILD_ID";
  if (existsSync(id) && statSync(id).mtimeMs >= statSync(new URL(import.meta.url)).mtimeMs) process.exit(0);
  process.argv.push("build", "--webpack");
}
process.env.NODE_ENV = "production";
await import("./node_modules/next/dist/bin/next");
