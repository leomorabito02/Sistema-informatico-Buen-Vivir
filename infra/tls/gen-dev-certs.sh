#!/usr/bin/env bash
# Generates a local development Root CA and TLS 1.3 leaf certificates (server + client)
# for mTLS gRPC and optional local HTTPS on api-gateway.
# Output directory (infra/tls/certs) is gitignored. Never commit generated keys.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OUT_DIR="${1:-${SCRIPT_DIR}/certs}"
DAYS="${CERT_DAYS:-365}"

mkdir -p "$OUT_DIR"
chmod 700 "$OUT_DIR"

if ! command -v openssl >/dev/null 2>&1; then
  echo "ERROR: openssl is required to generate local mTLS certificates." >&2
  exit 1
fi

echo "==> Generating local Dev Root CA in ${OUT_DIR}"
openssl req -x509 -newkey rsa:4096 -sha256 -days "$DAYS" -nodes \
  -keyout "${OUT_DIR}/ca.key" \
  -out "${OUT_DIR}/ca.crt" \
  -subj "/CN=BuenVivir Local Dev CA/O=CEI Buen Vivir" \
  -addext "basicConstraints=critical,CA:TRUE,pathlen:0" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  2>/dev/null

chmod 600 "${OUT_DIR}/ca.key"
chmod 644 "${OUT_DIR}/ca.crt"

# Services that participate in internal mTLS gRPC and/or HTTPS termination.
SERVICES=(
  "auth-service"
  "education-service"
  "notifications-service"
  "human-promotion"
  "labor-integration"
  "dashboard-service"
  "campaigns-service"
  "rxresume-service"
  "cv-renderer"
  "api-gateway"
)

for SVC in "${SERVICES[@]}"; do
  echo "==> Issuing leaf certificate for ${SVC}"
  EXT_FILE="$(mktemp)"
  cat > "$EXT_FILE" <<EOF
basicConstraints=CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth,clientAuth
subjectAltName=DNS:${SVC},DNS:localhost,IP:127.0.0.1
EOF

  openssl req -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
    -keyout "${OUT_DIR}/${SVC}.key" \
    -out "${OUT_DIR}/${SVC}.csr" \
    -subj "/CN=${SVC}/O=CEI Buen Vivir" \
    2>/dev/null

  openssl x509 -req -in "${OUT_DIR}/${SVC}.csr" \
    -CA "${OUT_DIR}/ca.crt" \
    -CAkey "${OUT_DIR}/ca.key" \
    -CAcreateserial \
    -out "${OUT_DIR}/${SVC}.crt" \
    -days "$DAYS" \
    -sha256 \
    -extfile "$EXT_FILE" \
    2>/dev/null

  rm -f "${OUT_DIR}/${SVC}.csr" "$EXT_FILE"
  # Readable inside non-root container users when mounted read-only under /etc/tls
  chmod 644 "${OUT_DIR}/${SVC}.crt"
  chmod 644 "${OUT_DIR}/${SVC}.key"
done

rm -f "${OUT_DIR}/ca.srl"
echo "Done. Certificates written to ${OUT_DIR}."
echo "Enable local mTLS in docker-compose with: GRPC_TLS_MODE=mtls docker compose up"
