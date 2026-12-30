#!/bin/bash
# Netlify build script: configures same-origin /api/* reverse proxy per environment.
set -euo pipefail

PROD_BACKEND="https://pizzas-ecos-backend-prod-872448320700.us-central1.run.app"
QA_BACKEND="https://pizzas-ecos-backend-qa-872448320700.us-central1.run.app"

SITE_URL="${URL:-${DEPLOY_PRIME_URL:-}}"
DEPLOY_CONTEXT="${CONTEXT:-}"

if [ -n "${BACKEND_ORIGIN:-}" ]; then
  TARGET_BACKEND="${BACKEND_ORIGIN%/}"
elif echo "${SITE_URL}" | grep -q "qa-ecos"; then
  TARGET_BACKEND="${QA_BACKEND}"
elif [ "${DEPLOY_CONTEXT}" = "production" ] || echo "${SITE_URL}" | grep -q "ecos-ventas-pizzas"; then
  TARGET_BACKEND="${PROD_BACKEND}"
else
  TARGET_BACKEND="${QA_BACKEND}"
fi

cat > frontend/_redirects <<EOF
/api/*  ${TARGET_BACKEND}/api/:splat  200!
/*      /404.html                     404
EOF

echo "Configured Netlify /api/* proxy -> ${TARGET_BACKEND}"
