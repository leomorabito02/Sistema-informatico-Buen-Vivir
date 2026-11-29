#!/usr/bin/env bash
# Idempotent GCP security provisioning for Sistema Informatico Buen Vivir:
#   1. Cloud KMS KeyRing + CMEK keys for Cloud Storage and Firestore (90-day rotation).
#   2. Service-agent IAM bindings so GCS and Firestore can use CMEK.
#   3. Google Secret Manager multi-version encryption KeyRings per service (JSON v2)
#      plus shared internal gRPC Service JWT signing secret.
#   4. Least-privilege Secret Accessor bindings for the Cloud Run runtime service account.
#
# Usage:
#   PROJECT_ID=ceibuenvivir REGION=us-central1 RUNTIME_SA=github-deployer@ceibuenvivir.iam.gserviceaccount.com \
#     ENV_SUFFIX=testing GCS_BUCKET=ceibuenvivir-bucket bash infra/security/setup-kms-secrets.sh
set -euo pipefail

export CLOUDSDK_CORE_DISABLE_PROMPTS=1
if ! command -v gcloud >/dev/null 2>&1 && [ -x "${HOME}/google-cloud-sdk/bin/gcloud" ]; then
  export PATH="${HOME}/google-cloud-sdk/bin:${PATH}"
fi

PROJECT_ID="${PROJECT_ID:?Set PROJECT_ID}"
REGION="${REGION:-us-central1}"
ENV_SUFFIX="${ENV_SUFFIX:-testing}" # testing | prod
RUNTIME_SA="${RUNTIME_SA:?Set RUNTIME_SA (Cloud Run runtime service account email)}"
KEYRING_NAME="${KEYRING_NAME:-buenvivir-cmek-${ENV_SUFFIX}}"
GCS_BUCKET="${GCS_BUCKET:-}" # Optional: if set, configures default KMS key on the bucket

for BIN in gcloud openssl; do
  if ! command -v "$BIN" >/dev/null 2>&1; then
    echo "ERROR: ${BIN} is required." >&2
    exit 1
  fi
done

PROJECT_NUMBER="$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')"
echo "==> Project: ${PROJECT_ID} (${PROJECT_NUMBER}) | Region: ${REGION} | Env: ${ENV_SUFFIX}"

echo "==> Enabling required APIs (Cloud KMS, Secret Manager)"
gcloud services enable cloudkms.googleapis.com secretmanager.googleapis.com \
  --project="$PROJECT_ID"

echo "==> Ensuring Cloud KMS KeyRing: ${KEYRING_NAME}"
if ! gcloud kms keyrings describe "$KEYRING_NAME" --location="$REGION" --project="$PROJECT_ID" >/dev/null 2>&1; then
  gcloud kms keyrings create "$KEYRING_NAME" --location="$REGION" --project="$PROJECT_ID"
fi

ensure_cmek_key() {
  local KEY_NAME="$1"
  if ! gcloud kms keys describe "$KEY_NAME" --keyring="$KEYRING_NAME" --location="$REGION" --project="$PROJECT_ID" >/dev/null 2>&1; then
    echo "    Creating KMS key ${KEY_NAME} (90d rotation)"
    gcloud kms keys create "$KEY_NAME" \
      --keyring="$KEYRING_NAME" \
      --location="$REGION" \
      --purpose="encryption" \
      --rotation-period="90d" \
      --next-rotation-time="$(date -u -d '+90 days' '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null || date -u -v+90d '+%Y-%m-%dT%H:%M:%SZ')" \
      --project="$PROJECT_ID"
  else
    echo "    KMS key ${KEY_NAME} already exists"
  fi
}

ensure_cmek_key "gcs-cmek-key"
ensure_cmek_key "firestore-cmek-key"

GCS_KEY_RESOURCE="projects/${PROJECT_ID}/locations/${REGION}/keyRings/${KEYRING_NAME}/cryptoKeys/gcs-cmek-key"
FS_KEY_RESOURCE="projects/${PROJECT_ID}/locations/${REGION}/keyRings/${KEYRING_NAME}/cryptoKeys/firestore-cmek-key"

echo "==> Granting Cloud KMS CryptoKey Encrypter/Decrypter to GCP service agents"
GCS_SA="$(gcloud storage service-agent --project="$PROJECT_ID" 2>/dev/null | tr -d '[:space:]' || true)"
if [ -z "$GCS_SA" ] && command -v gsutil >/dev/null 2>&1; then
  GCS_SA="$(gsutil kms serviceaccount -p "$PROJECT_ID" 2>/dev/null | tail -n 1 | tr -d '[:space:]' || true)"
fi
GCS_SA="${GCS_SA:-service-${PROJECT_NUMBER}@gs-project-accounts.iam.gserviceaccount.com}"
if ! gcloud kms keys add-iam-policy-binding "gcs-cmek-key" \
  --keyring="$KEYRING_NAME" \
  --location="$REGION" \
  --member="serviceAccount:${GCS_SA}" \
  --role="roles/cloudkms.cryptoKeyEncrypterDecrypter" \
  --project="$PROJECT_ID" >/dev/null 2>&1; then
  echo "    WARN: could not bind ${GCS_SA} on gcs-cmek-key yet (retry after service-agent propagation)"
fi

FIRESTORE_SA="service-${PROJECT_NUMBER}@gcp-sa-firestore.iam.gserviceaccount.com"
if ! gcloud kms keys add-iam-policy-binding "firestore-cmek-key" \
  --keyring="$KEYRING_NAME" \
  --location="$REGION" \
  --member="serviceAccount:${FIRESTORE_SA}" \
  --role="roles/cloudkms.cryptoKeyEncrypterDecrypter" \
  --project="$PROJECT_ID" >/dev/null 2>&1; then
  echo "    INFO: ${FIRESTORE_SA} not provisioned yet; skipped firestore-cmek-key binding"
fi

if [ -n "$GCS_BUCKET" ]; then
  echo "==> Setting default CMEK key on gs://${GCS_BUCKET}"
  gcloud storage buckets update "gs://${GCS_BUCKET}" \
    --default-encryption-key="$GCS_KEY_RESOURCE" \
    --project="$PROJECT_ID"
fi

# Helper: create a Secret Manager secret with an initial multi-version JSON keyring payload
# ONLY if the secret does not yet exist (idempotent; never overwrites active keys!).
ensure_keyring_secret() {
  local SECRET_NAME="$1"
  if ! gcloud secrets describe "$SECRET_NAME" --project="$PROJECT_ID" >/dev/null 2>&1; then
    echo "    Creating Secret Manager keyring: ${SECRET_NAME}"
    local K1 BLIND_KEY PAYLOAD
    K1="$(openssl rand -base64 32)"
    BLIND_KEY="$(openssl rand -base64 32)"
    PAYLOAD="$(printf '{"active":"k1","blind_index_key":"blind-k1","keys":{"k1":"%s","blind-k1":"%s"}}' "$K1" "$BLIND_KEY")"
    gcloud secrets create "$SECRET_NAME" \
      --replication-policy="user-managed" \
      --locations="$REGION" \
      --project="$PROJECT_ID" >/dev/null
    printf '%s' "$PAYLOAD" | gcloud secrets versions add "$SECRET_NAME" \
      --data-file=- \
      --project="$PROJECT_ID" >/dev/null
  else
    echo "    Secret ${SECRET_NAME} already exists (preserving current versions)"
  fi

  gcloud secrets add-iam-policy-binding "$SECRET_NAME" \
    --member="serviceAccount:${RUNTIME_SA}" \
    --role="roles/secretmanager.secretAccessor" \
    --project="$PROJECT_ID" >/dev/null
}

echo "==> Provisioning per-service encryption KeyRings in Secret Manager"
SERVICES=(
  "auth"
  "education"
  "rxresume"
  "notifications"
  "dashboard"
  "labor-integration"
  "campaigns"
)

for SVC in "${SERVICES[@]}"; do
  ensure_keyring_secret "buenvivir-${SVC}-enc-keys-${ENV_SUFFIX}"
done

# human-promotion preserves the repository's existing HUMAN_PROMOTION_ENCRYPTION_KEY_SECRET naming.
HP_SECRET_NAME="human-promotion-encryption-key-${ENV_SUFFIX}"
ensure_keyring_secret "$HP_SECRET_NAME"

# Shared HS256 secret for internal inter-service gRPC Service JWTs.
GRPC_JWT_SECRET="buenvivir-internal-grpc-jwt-${ENV_SUFFIX}"
if ! gcloud secrets describe "$GRPC_JWT_SECRET" --project="$PROJECT_ID" >/dev/null 2>&1; then
  echo "    Creating internal gRPC JWT secret: ${GRPC_JWT_SECRET}"
  gcloud secrets create "$GRPC_JWT_SECRET" \
    --replication-policy="user-managed" \
    --locations="$REGION" \
    --project="$PROJECT_ID" >/dev/null
  openssl rand -base64 48 | tr -d '\n' | gcloud secrets versions add "$GRPC_JWT_SECRET" \
    --data-file=- \
    --project="$PROJECT_ID" >/dev/null
else
  echo "    Secret ${GRPC_JWT_SECRET} already exists"
fi

gcloud secrets add-iam-policy-binding "$GRPC_JWT_SECRET" \
  --member="serviceAccount:${RUNTIME_SA}" \
  --role="roles/secretmanager.secretAccessor" \
  --project="$PROJECT_ID" >/dev/null

echo ""
echo "==> Provisioning complete. Configure these GitHub Environment Variables (${ENV_SUFFIX}):"
for SVC in "${SERVICES[@]}"; do
  UPPER_SVC="$(echo "$SVC" | tr '[:lower:]-' '[:upper:]_')"
  echo "  ${UPPER_SVC}_ENCRYPTION_KEYS_SECRET=projects/${PROJECT_ID}/secrets/buenvivir-${SVC}-enc-keys-${ENV_SUFFIX}/versions/latest"
done
echo "  HUMAN_PROMOTION_ENCRYPTION_KEY_SECRET=projects/${PROJECT_ID}/secrets/${HP_SECRET_NAME}/versions/latest"
echo "  INTERNAL_GRPC_JWT_SECRET_NAME=buenvivir-internal-grpc-jwt-${ENV_SUFFIX}"
echo "  GCS_CMEK_KEY=${GCS_KEY_RESOURCE}"
echo "  FIRESTORE_CMEK_KEY=${FS_KEY_RESOURCE}"
echo ""
echo "Note: For human-promotion existing v1 data, keep the legacy 32-byte key as k1 in"
echo "${HP_SECRET_NAME} ({\"active\":\"k2\",\"blind_index_key\":\"blind-k2\",\"keys\":{\"k1\":\"<old>\",\"k2\":\"<new>\",\"blind-k2\":\"<blind>\"}}) after deploying the new image."
