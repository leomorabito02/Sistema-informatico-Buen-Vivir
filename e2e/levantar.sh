#!/usr/bin/env bash
# Levanta SOLO el stack e2e (no toca el stack habitual), controla el
# aislamiento y, si da OK, crea los usuarios de prueba.
# Uso, desde la raíz del repo: bash e2e/levantar.sh
set -euo pipefail
cd "$(dirname "$0")/.."

# Python puede llamarse python, python3 o py según la instalación.
PY=""
for c in python python3 py; do
  if command -v "$c" >/dev/null 2>&1 && "$c" -c "import sys" >/dev/null 2>&1; then PY="$c"; break; fi
done
if [ -z "$PY" ]; then echo "No encontré Python (python, python3 ni py)."; exit 1; fi

# Nombrar los servicios es lo que evita levantar o reconstruir el stack
# habitual: "--profile e2e up" sin nombres levantaría todo.
# Hasta 3 intentos: la descarga de dependencias (Go, npm) a veces se corta
# por fallas de red ajenas al código.
for intento in 1 2 3; do
  if docker compose --profile e2e up -d --build e2e-gateway e2e-frontend; then break; fi
  if [ "$intento" = 3 ]; then echo "El stack e2e no se pudo construir en 3 intentos."; exit 1; fi
  echo "Falló el intento $intento de construir el stack e2e; reintento en 15 s."
  sleep 15
done

"$PY" e2e/verificar_aislamiento.py

docker compose --profile e2e-sembrar run --rm --build e2e-sembrar

echo
echo "Listo: frontend en http://localhost:14200, gateway en http://localhost:18080"
