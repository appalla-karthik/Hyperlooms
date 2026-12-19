#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Use the workspace's pinned pnpm even if the host has a different default.
npx --yes "$(node -p 'require("./package.json").packageManager')" install --frozen-lockfile --prod=false
cd apps/web
node node_modules/next/dist/bin/next build

# Next standalone omits public files and browser bundles.
app=.next/standalone/apps/web
test -f "$app/server.js"
mkdir -p "$app/.next/static" "$app/public"
cp -R .next/static/. "$app/.next/static/"
cp -R public/. "$app/public/"
