#!/usr/bin/env bash
# Compiles canonical protobuf contracts under pkg/proto/ and synchronizes generated
# Go stubs into every microservice module that produces or consumes them.
#
# Usage:
#   scripts/sync-proto.sh          # regenerate and sync stubs
#   scripts/sync-proto.sh --check  # fail if any generated file is stale (CI)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CHECK=false
[[ "${1:-}" == "--check" ]] && CHECK=true

export PATH="$(go env GOPATH)/bin:$HOME/.local/bin:$PATH"

if ! command -v protoc >/dev/null 2>&1; then
  echo "protoc not found in PATH" >&2
  exit 1
fi

# Canonical proto specs: <pkg_name>:<proto_file>
PROTOS=(
  "authpb:auth.proto"
  "educationpb:education.proto"
  "notificationpb:notification.proto"
  "humanpromotionpb:human_promotion.proto"
  "laborpb:labor.proto"
  "cvrendererpb:cv_renderer.proto"
)

# Service copy targets: <service>:<pb_packages>
TARGETS=(
  "auth:authpb notificationpb"
  "education:authpb educationpb"
  "human-promotion:authpb educationpb humanpromotionpb"
  "labor-integration:authpb educationpb laborpb"
  "notifications:authpb notificationpb"
  "dashboard:authpb educationpb humanpromotionpb laborpb"
  "rxresume:cvrendererpb"
)

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

compile_proto() {
  local pkg="$1" proto_file="$2" go_pkg="$3" out_dir="$4"
  mkdir -p "$out_dir"
  protoc \
    -I "$ROOT/pkg/proto/$pkg" \
    --go_out="$out_dir" \
    --go_opt=paths=source_relative \
    --go_opt="M${proto_file}=${go_pkg}" \
    --go-grpc_out="$out_dir" \
    --go-grpc_opt=paths=source_relative \
    --go-grpc_opt="M${proto_file}=${go_pkg}" \
    "$ROOT/pkg/proto/$pkg/$proto_file"
}

status=0

# 1) Compile canonical pkg/proto/<pkg> stubs
for entry in "${PROTOS[@]}"; do
  pkg="${entry%%:*}"
  proto_file="${entry#*:}"
  tmp_out="$TMP_DIR/pkg/$pkg"
  compile_proto "$pkg" "$proto_file" "buenvivir/pkg/proto/$pkg" "$tmp_out"

  for gen in "$tmp_out"/*.pb.go; do
    dst="$ROOT/pkg/proto/$pkg/$(basename "$gen")"
    if $CHECK; then
      if [[ ! -f "$dst" ]] || ! diff -q "$gen" "$dst" >/dev/null; then
        echo "stale proto stub: pkg/proto/$pkg/$(basename "$gen")"
        status=1
      fi
    else
      cp "$gen" "$dst"
    fi
  done
done

# 2) Compile and sync per-service stubs under <svc>/api/proto/<pkg>
for target in "${TARGETS[@]}"; do
  svc="${target%%:*}"
  mod="buenvivir/${svc}"
  [[ "$svc" == "auth" ]] && mod="auth"

  for pkg in ${target#*:}; do
    proto_file=""
    for entry in "${PROTOS[@]}"; do
      if [[ "${entry%%:*}" == "$pkg" ]]; then
        proto_file="${entry#*:}"
        break
      fi
    done

    tmp_out="$TMP_DIR/$svc/$pkg"
    compile_proto "$pkg" "$proto_file" "${mod}/api/proto/${pkg}" "$tmp_out"

    dst_dir="$ROOT/$svc/api/proto/$pkg"
    mkdir -p "$dst_dir"
    for gen in "$tmp_out"/*.pb.go; do
      dst="$dst_dir/$(basename "$gen")"
      if $CHECK; then
        if [[ ! -f "$dst" ]] || ! diff -q "$gen" "$dst" >/dev/null; then
          echo "stale proto stub: $svc/api/proto/$pkg/$(basename "$gen")"
          status=1
        fi
      else
        cp "$gen" "$dst"
      fi
    done
    if ! $CHECK; then
      echo "ok: $svc/api/proto/$pkg"
    fi
  done
done

if $CHECK && [[ $status -ne 0 ]]; then
  echo "Run scripts/sync-proto.sh and commit updated protobuf stubs." >&2
fi
exit $status
