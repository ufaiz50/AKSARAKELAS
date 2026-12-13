#!/usr/bin/env bash
# ==============================================================================
# Aksara Kelas — Encrypted PostgreSQL Backup Script
# ==============================================================================
# Produces compressed custom-format PostgreSQL dumps (`pg_dump -Fc`), computes
# SHA-256 checksums, encrypts with `age` or `openssl` (AES-256-CBC + PBKDF2),
# and stores into tiered daily (7d) / weekly (4w) / monthly (12m) destinations.
#
# Never writes unencrypted dumps to persistent destinations or logs secrets/PII.
# ==============================================================================

set -euo pipefail
umask 077

SCRIPT_NAME="$(basename "$0")"
CURRENT_STEP="init"
TMP_DIR=""

# Defaults (override via environment variables or CLI flags)
PG_CONTAINER="${PG_CONTAINER:-aksarakelas-postgres}"
BACKUP_MODE="${BACKUP_MODE:-}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_USER="${DB_USER:-postgres}"
DB_NAME="${DB_NAME:-aksarakelas_db}"

BACKUP_AGE_PUBLIC_KEY="${BACKUP_AGE_PUBLIC_KEY:-}"
BACKUP_ENCRYPTION_KEY="${BACKUP_ENCRYPTION_KEY:-}"
BACKUP_LOCAL_DIR="${BACKUP_LOCAL_DIR:-}"
BACKUP_RCLONE_REMOTE="${BACKUP_RCLONE_REMOTE:-}"
BACKUP_S3_BUCKET="${BACKUP_S3_BUCKET:-}"
BACKUP_S3_ENDPOINT="${BACKUP_S3_ENDPOINT:-}"
BACKUP_S3_PREFIX="${BACKUP_S3_PREFIX:-postgres}"
BACKUP_ALERT_WEBHOOK_URL="${BACKUP_ALERT_WEBHOOK_URL:-}"

BACKUP_RETENTION_DAILY_DAYS="${BACKUP_RETENTION_DAILY_DAYS:-7}"
BACKUP_RETENTION_WEEKLY_DAYS="${BACKUP_RETENTION_WEEKLY_DAYS:-28}"
BACKUP_RETENTION_MONTHLY_DAYS="${BACKUP_RETENTION_MONTHLY_DAYS:-365}"

usage() {
  cat <<EOF
Usage: ${SCRIPT_NAME} [OPTIONS]

Encrypted PostgreSQL backup for Aksara Kelas.

Options:
  --local-dir <dir>       Write encrypted backups into <dir>/{daily,weekly,monthly}
  --container <name>      Run pg_dump inside Docker container (default: aksarakelas-postgres)
  --direct                Run pg_dump directly against DB_HOST:DB_PORT
  --db-name <name>        Database name (default: ${DB_NAME})
  --db-user <user>        Database user (default: ${DB_USER})
  -h, --help              Show this help message

Required Encryption (at least one):
  BACKUP_AGE_PUBLIC_KEY   age recipient public key (preferred, produces .dump.age)
  BACKUP_ENCRYPTION_KEY   Passphrase for openssl AES-256-CBC PBKDF2 (produces .dump.enc)

Destinations (at least one):
  BACKUP_LOCAL_DIR / --local-dir   Local directory destination
  BACKUP_RCLONE_REMOTE             rclone remote path (e.g. r2:aksarakelas-backups/postgres)
  BACKUP_S3_BUCKET                 S3 / Cloudflare R2 / MinIO bucket name
  BACKUP_S3_ENDPOINT               Optional custom S3 endpoint URL (for R2/MinIO)

Optional Alerts:
  BACKUP_ALERT_WEBHOOK_URL         Webhook URL receiving minimal sanitized failure JSON
EOF
}

log() {
  printf '[%s] [backup] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"
}

die() {
  printf '[%s] [backup] ERROR: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2
  exit 1
}

sanitize_json_str() {
  printf '%s' "$1" | tr -cd '[:alnum:]._:/ -' | sed 's/\\/\\\\/g; s/"/\\"/g'
}

send_failure_alert() {
  local exit_code="$1"
  if [[ -z "${BACKUP_ALERT_WEBHOOK_URL}" ]] || ! command -v curl >/dev/null 2>&1; then
    return 0
  fi

  local host_safe step_safe ts payload
  host_safe="$(sanitize_json_str "$(hostname -s 2>/dev/null || echo unknown)")"
  step_safe="$(sanitize_json_str "${CURRENT_STEP}")"
  ts="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  payload="$(printf '{"service":"aksarakelas-postgres-backup","status":"failed","host":"%s","step":"%s","exit_code":%d,"timestamp":"%s"}' \
    "${host_safe}" "${step_safe}" "${exit_code}" "${ts}")"

  curl -fsS --max-time 10 -X POST \
    -H "Content-Type: application/json" \
    -d "${payload}" \
    "${BACKUP_ALERT_WEBHOOK_URL}" >/dev/null 2>&1 || true
}

cleanup() {
  if [[ -n "${TMP_DIR}" && -d "${TMP_DIR}" ]]; then
    rm -rf "${TMP_DIR}"
  fi
}

on_error() {
  local exit_code="$?"
  send_failure_alert "${exit_code}"
  exit "${exit_code}"
}

trap on_error ERR
trap cleanup EXIT

# Parse CLI flags
while [[ $# -gt 0 ]]; do
  case "$1" in
    --local-dir)
      [[ $# -ge 2 ]] || die "--local-dir requires a value"
      BACKUP_LOCAL_DIR="$2"
      shift 2
      ;;
    --container)
      [[ $# -ge 2 ]] || die "--container requires a value"
      PG_CONTAINER="$2"
      BACKUP_MODE="docker"
      shift 2
      ;;
    --direct)
      BACKUP_MODE="direct"
      shift
      ;;
    --db-name)
      [[ $# -ge 2 ]] || die "--db-name requires a value"
      DB_NAME="$2"
      shift 2
      ;;
    --db-user)
      [[ $# -ge 2 ]] || die "--db-user requires a value"
      DB_USER="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      die "Unknown option: $1 (use --help for usage)"
      ;;
  esac
done

CURRENT_STEP="validate_config"

if [[ -z "${BACKUP_MODE}" ]]; then
  if [[ -n "${PG_CONTAINER}" ]]; then
    BACKUP_MODE="docker"
  else
    BACKUP_MODE="direct"
  fi
fi

# Enforce encryption key presence — never allow unencrypted backups
ENCRYPTION_ENGINE=""
if [[ -n "${BACKUP_AGE_PUBLIC_KEY}" ]]; then
  command -v age >/dev/null 2>&1 || die "BACKUP_AGE_PUBLIC_KEY is set, but 'age' binary was not found in PATH"
  ENCRYPTION_ENGINE="age"
elif [[ -n "${BACKUP_ENCRYPTION_KEY}" ]]; then
  command -v openssl >/dev/null 2>&1 || die "BACKUP_ENCRYPTION_KEY is set, but 'openssl' binary was not found in PATH"
  ENCRYPTION_ENGINE="openssl"
else
  die "Refusing to create unencrypted backup: set BACKUP_AGE_PUBLIC_KEY or BACKUP_ENCRYPTION_KEY"
fi

# Enforce at least one destination
if [[ -z "${BACKUP_LOCAL_DIR}" && -z "${BACKUP_RCLONE_REMOTE}" && -z "${BACKUP_S3_BUCKET}" ]]; then
  die "No backup destination configured: set --local-dir / BACKUP_LOCAL_DIR, BACKUP_RCLONE_REMOTE, or BACKUP_S3_BUCKET"
fi

command -v sha256sum >/dev/null 2>&1 || die "'sha256sum' binary is required"

if [[ "${BACKUP_MODE}" == "docker" ]]; then
  command -v docker >/dev/null 2>&1 || die "'docker' binary is required in container mode"
  [[ "$(docker inspect -f '{{.State.Running}}' "${PG_CONTAINER}" 2>/dev/null || echo false)" == "true" ]] \
    || die "PostgreSQL container '${PG_CONTAINER}' is not running"
else
  command -v pg_dump >/dev/null 2>&1 || die "'pg_dump' binary is required in direct mode"
fi

if [[ -n "${BACKUP_RCLONE_REMOTE}" ]]; then
  command -v rclone >/dev/null 2>&1 || die "BACKUP_RCLONE_REMOTE is set, but 'rclone' binary was not found"
fi

if [[ -n "${BACKUP_S3_BUCKET}" ]]; then
  command -v aws >/dev/null 2>&1 || die "BACKUP_S3_BUCKET is set, but 'aws' CLI was not found"
fi

CURRENT_STEP="prepare_staging"
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/aksarakelas-backup.XXXXXX")"
chmod 700 "${TMP_DIR}"

TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"
BASE_NAME="${DB_NAME}_${TIMESTAMP}"
PLAIN_DUMP="${TMP_DIR}/${BASE_NAME}.dump"

CURRENT_STEP="pg_dump"
log "Starting PostgreSQL custom-format dump (mode=${BACKUP_MODE}, db=${DB_NAME})"
if [[ "${BACKUP_MODE}" == "docker" ]]; then
  (
    DOCKER_EXEC_ARGS=(-i)
    if [[ -n "${PGPASSWORD:-${DB_PASSWORD:-}}" ]]; then
      export PGPASSWORD="${PGPASSWORD:-${DB_PASSWORD:-}}"
      DOCKER_EXEC_ARGS+=(-e PGPASSWORD)
    fi
    exec docker exec "${DOCKER_EXEC_ARGS[@]}" "${PG_CONTAINER}" \
      pg_dump -U "${DB_USER}" -d "${DB_NAME}" -Fc --no-owner --no-acl
  ) > "${PLAIN_DUMP}"
else
  PGPASSWORD="${PGPASSWORD:-${DB_PASSWORD:-}}" \
    pg_dump -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${DB_NAME}" \
      -Fc --no-owner --no-acl -f "${PLAIN_DUMP}"
fi

[[ -s "${PLAIN_DUMP}" ]] || die "pg_dump produced an empty file"
DUMP_MAGIC="$(head -c 5 "${PLAIN_DUMP}" 2>/dev/null || true)"
[[ "${DUMP_MAGIC}" == "PGDMP" ]] || die "pg_dump output does not have valid PGDMP custom archive header"

CURRENT_STEP="encrypt"
if [[ "${ENCRYPTION_ENGINE}" == "age" ]]; then
  ARTIFACT_NAME="${BASE_NAME}.dump.age"
  ARTIFACT_PATH="${TMP_DIR}/${ARTIFACT_NAME}"
  age -r "${BACKUP_AGE_PUBLIC_KEY}" -o "${ARTIFACT_PATH}" "${PLAIN_DUMP}"
else
  ARTIFACT_NAME="${BASE_NAME}.dump.enc"
  ARTIFACT_PATH="${TMP_DIR}/${ARTIFACT_NAME}"
  BACKUP_ENCRYPTION_KEY="${BACKUP_ENCRYPTION_KEY}" \
    openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt \
      -in "${PLAIN_DUMP}" -out "${ARTIFACT_PATH}" \
      -pass env:BACKUP_ENCRYPTION_KEY
fi

# Remove plaintext dump immediately after encryption
rm -f "${PLAIN_DUMP}"
[[ -s "${ARTIFACT_PATH}" ]] || die "Encrypted backup artifact is empty"

CURRENT_STEP="checksum"
CHECKSUM_NAME="${ARTIFACT_NAME}.sha256"
CHECKSUM_PATH="${TMP_DIR}/${CHECKSUM_NAME}"
(
  cd "${TMP_DIR}"
  sha256sum "${ARTIFACT_NAME}" > "${CHECKSUM_NAME}"
)

# Determine retention tiers (always daily; Sundays -> weekly; day 01 -> monthly)
TIERS=("daily")
if [[ "$(date -u +%u)" == "7" ]]; then
  TIERS+=("weekly")
fi
if [[ "$(date -u +%d)" == "01" ]]; then
  TIERS+=("monthly")
fi

tier_retention_days() {
  case "$1" in
    daily)   printf '%s' "${BACKUP_RETENTION_DAILY_DAYS}" ;;
    weekly)  printf '%s' "${BACKUP_RETENTION_WEEKLY_DAYS}" ;;
    monthly) printf '%s' "${BACKUP_RETENTION_MONTHLY_DAYS}" ;;
    *)       printf '7' ;;
  esac
}

# Destination 1: Local directory (useful for VPS staging / local DR drills)
if [[ -n "${BACKUP_LOCAL_DIR}" ]]; then
  CURRENT_STEP="copy_local"
  for tier in "${TIERS[@]}"; do
    dest_dir="${BACKUP_LOCAL_DIR%/}/${tier}"
    mkdir -p "${dest_dir}"
    chmod 700 "${dest_dir}"
    cp -f "${ARTIFACT_PATH}" "${dest_dir}/${ARTIFACT_NAME}"
    cp -f "${CHECKSUM_PATH}" "${dest_dir}/${CHECKSUM_NAME}"
    chmod 600 "${dest_dir}/${ARTIFACT_NAME}" "${dest_dir}/${CHECKSUM_NAME}"
    log "Saved local ${tier} backup: ${dest_dir}/${ARTIFACT_NAME}"
  done

  CURRENT_STEP="prune_local"
  for tier in daily weekly monthly; do
    dest_dir="${BACKUP_LOCAL_DIR%/}/${tier}"
    if [[ -d "${dest_dir}" ]]; then
      days="$(tier_retention_days "${tier}")"
      find "${dest_dir}" -maxdepth 1 -type f \
        \( -name '*.dump.age' -o -name '*.dump.enc' -o -name '*.sha256' \) \
        -mtime +"${days}" -delete
    fi
  done
fi

# Destination 2: rclone off-site sync
if [[ -n "${BACKUP_RCLONE_REMOTE}" ]]; then
  CURRENT_STEP="upload_rclone"
  remote_base="${BACKUP_RCLONE_REMOTE%/}"
  for tier in "${TIERS[@]}"; do
    rclone copy "${ARTIFACT_PATH}" "${remote_base}/${tier}/"
    rclone copy "${CHECKSUM_PATH}" "${remote_base}/${tier}/"
    log "Uploaded rclone ${tier} backup: ${remote_base}/${tier}/${ARTIFACT_NAME}"
  done

  CURRENT_STEP="prune_rclone"
  for tier in daily weekly monthly; do
    days="$(tier_retention_days "${tier}")"
    rclone delete "${remote_base}/${tier}/" --min-age "${days}d" >/dev/null 2>&1 || true
  done
fi

# Destination 3: AWS S3 / Cloudflare R2 / MinIO
if [[ -n "${BACKUP_S3_BUCKET}" ]]; then
  CURRENT_STEP="upload_s3"
  AWS_ARGS=()
  if [[ -n "${BACKUP_S3_ENDPOINT}" ]]; then
    AWS_ARGS+=(--endpoint-url "${BACKUP_S3_ENDPOINT}")
  fi

  clean_prefix="${BACKUP_S3_PREFIX#/}"
  clean_prefix="${clean_prefix%/}"
  if [[ -n "${clean_prefix}" ]]; then
    clean_prefix="${clean_prefix}/"
  fi

  for tier in "${TIERS[@]}"; do
    s3_tier_uri="s3://${BACKUP_S3_BUCKET}/${clean_prefix}${tier}"
    aws "${AWS_ARGS[@]}" s3 cp "${ARTIFACT_PATH}" "${s3_tier_uri}/${ARTIFACT_NAME}" --only-show-errors
    aws "${AWS_ARGS[@]}" s3 cp "${CHECKSUM_PATH}" "${s3_tier_uri}/${CHECKSUM_NAME}" --only-show-errors
    log "Uploaded S3 ${tier} backup: ${s3_tier_uri}/${ARTIFACT_NAME}"
  done

  CURRENT_STEP="prune_s3"
  for tier in daily weekly monthly; do
    days="$(tier_retention_days "${tier}")"
    cutoff_iso="$(date -u -d "${days} days ago" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || true)"
    if [[ -n "${cutoff_iso}" ]]; then
      old_keys="$(aws "${AWS_ARGS[@]}" s3api list-objects-v2 \
        --bucket "${BACKUP_S3_BUCKET}" \
        --prefix "${clean_prefix}${tier}/" \
        --query "Contents[?LastModified<='${cutoff_iso}'].Key" \
        --output text 2>/dev/null || true)"
      if [[ -n "${old_keys}" && "${old_keys}" != "None" ]]; then
        for key in ${old_keys}; do
          aws "${AWS_ARGS[@]}" s3 rm "s3://${BACKUP_S3_BUCKET}/${key}" --only-show-errors || true
        done
      fi
    fi
  done
fi

CURRENT_STEP="complete"
ARTIFACT_BYTES="$(wc -c < "${ARTIFACT_PATH}" | tr -d '[:space:]')"
log "Backup complete: artifact=${ARTIFACT_NAME} engine=${ENCRYPTION_ENGINE} bytes=${ARTIFACT_BYTES} tiers=${TIERS[*]}"
