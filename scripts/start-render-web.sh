#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Only the platform or an explicit custom domain can set the callback origin.
origin="${HYPERLOOMS_WEB_ORIGIN:-${RENDER_EXTERNAL_URL:?Missing Render URL}}"
export HYPERLOOMS_WEB_ORIGIN="${origin%/}"
export HOSTNAME=0.0.0.0
: "${HYPERLOOMS_WEB_SESSION_KEY:?Missing web session key}"
exec node apps/web/.next/standalone/apps/web/server.js
