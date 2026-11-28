#!/usr/bin/env bash
# Master orchestrator for staged data encryption backfill and verification
# across all 8 Go microservices of Sistema Informatico Buen Vivir.
#
# NEVER modifies production databases unless --mode encrypt --dry-run=false --confirm-backup
# are explicitly supplied. SQL cutover statements are only printed (never auto-executed).
#
# Usage:
#   bash scripts/seguridad/migrar_cifrado.sh --service all --mode dry-run
#   bash scripts/seguridad/migrar_cifrado.sh --service auth --mode encrypt --confirm-backup
#   bash scripts/seguridad/migrar_cifrado.sh --service all --mode verify
#   bash scripts/seguridad/migrar_cifrado.sh --service auth --mode cutover-sql
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

SERVICE="all"
MODE="dry-run"
BATCH_SIZE="100"
CONFIRM_BACKUP="false"
EXTRA_FLAGS=()

usage() {
  cat <<EOF
Usage: $0 [options]
  --service <name|all>    Target service (auth|education|human-promotion|rxresume|notifications|dashboard|labor-integration|campaigns|all)
  --mode <mode>           dry-run (default) | encrypt | verify | cutover-sql
  --batch-size <n>        Batch size per iteration (default: 100)
  --confirm-backup        Required for --mode encrypt (live writes)
  --skip-gcs              Skip Cloud Storage stream encryption backfill
  --skip-firestore        Skip Firestore backfill
  -h, --help              Show this help
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --service)
      SERVICE="${2:?Missing value for --service}"
      shift 2
      ;;
    --mode)
      MODE="${2:?Missing value for --mode}"
      shift 2
      ;;
    --batch-size)
      BATCH_SIZE="${2:?Missing value for --batch-size}"
      shift 2
      ;;
    --confirm-backup)
      CONFIRM_BACKUP="true"
      shift
      ;;
    --skip-gcs|--skip-firestore|--include-audit-with-trigger-bypass)
      EXTRA_FLAGS+=("$1")
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: Unknown option $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

ALL_SERVICES=(
  "auth"
  "education"
  "human-promotion"
  "rxresume"
  "notifications"
  "dashboard"
  "labor-integration"
  "campaigns"
)

TARGETS=()
if [[ "$SERVICE" == "all" ]]; then
  TARGETS=("${ALL_SERVICES[@]}")
else
  FOUND="false"
  for S in "${ALL_SERVICES[@]}"; do
    if [[ "$S" == "$SERVICE" ]]; then
      FOUND="true"
      TARGETS=("$SERVICE")
      break
    fi
  done
  if [[ "$FOUND" != "true" ]]; then
    echo "ERROR: Unknown service '${SERVICE}'. Valid: ${ALL_SERVICES[*]} all" >&2
    exit 2
  fi
fi

CLI_FLAGS=("--batch-size=${BATCH_SIZE}")
case "$MODE" in
  dry-run)
    CLI_FLAGS+=("--mode=encrypt" "--dry-run=true")
    ;;
  encrypt)
    if [[ "$CONFIRM_BACKUP" != "true" ]]; then
      echo "ERROR: Refusing live --mode encrypt without --confirm-backup." >&2
      echo "Take verified Neon + Firestore + GCS backups first, then re-run with --confirm-backup." >&2
      exit 2
    fi
    CLI_FLAGS+=("--mode=encrypt" "--dry-run=false" "--confirm-backup=true")
    ;;
  verify)
    CLI_FLAGS+=("--mode=verify" "--dry-run=true")
    ;;
  cutover-sql)
    CLI_FLAGS+=("--mode=cutover-sql" "--dry-run=true")
    ;;
  *)
    echo "ERROR: Unsupported --mode '${MODE}' (expected dry-run|encrypt|verify|cutover-sql)" >&2
    exit 2
    ;;
esac

if [[ ${#EXTRA_FLAGS[@]} -gt 0 ]]; then
  CLI_FLAGS+=("${EXTRA_FLAGS[@]}")
fi

echo "==> Encryption Backfill Orchestrator | mode=${MODE} | targets=${TARGETS[*]}"
FAILURES=0

for SVC in "${TARGETS[@]}"; do
  echo ""
  echo "----------------------------------------------------------------"
  echo "==> Running encrypt-backfill for service: ${SVC}"
  echo "----------------------------------------------------------------"
  if ! (cd "${ROOT_DIR}/${SVC}" && go run ./cmd/encrypt-backfill "${CLI_FLAGS[@]}"); then
    echo "ERROR: encrypt-backfill failed for service ${SVC}" >&2
    FAILURES=$((FAILURES + 1))
  fi
done

echo ""
if [[ "$FAILURES" -gt 0 ]]; then
  echo "Completed with ${FAILURES} service failure(s)." >&2
  exit 1
fi

echo "All targeted services completed successfully (mode=${MODE})."
