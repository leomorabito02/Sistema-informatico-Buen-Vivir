#!/usr/bin/env bash
# Baja y borra SOLO los contenedores e2e (no toca el stack habitual).
# Como no tienen volúmenes, se pierden todos los datos de prueba.
# Uso, desde la raíz del repo: bash e2e/bajar.sh
set -euo pipefail
cd "$(dirname "$0")/.."

# Python puede llamarse python, python3 o py según la instalación.
PY=""
for c in python python3 py; do
  if command -v "$c" >/dev/null 2>&1 && "$c" -c "import sys" >/dev/null 2>&1; then PY="$c"; break; fi
done
if [ -z "$PY" ]; then echo "No encontré Python (python, python3 ni py)."; exit 1; fi

# "--profile e2e down" bajaría también el stack habitual: por eso se
# borran los servicios e2e por nombre.
servicios=$(docker compose --profile e2e --profile e2e-sembrar config --services | grep '^e2e-')
# shellcheck disable=SC2086
docker compose --profile e2e --profile e2e-sembrar rm --stop --force $servicios

proyecto=$(docker compose config --format json | "$PY" -c "import json,sys; print(json.load(sys.stdin)['name'])")
docker network rm "${proyecto}_e2e-interna" "${proyecto}_e2e-publica" 2>/dev/null || true
echo "Stack e2e bajado."
