#!/usr/bin/env bash
# ==============================================================================
# Aksara Kelas — Encrypted PostgreSQL Restore & DR Verification Script
# ==============================================================================
# Verifies SHA-256 checksum, decrypts age/OpenSSL archive, restores into an
# isolated scratch verification database (`aksarakelas_restore_verify`) by
# default, validates critical tables & finalized report_cards SHA-256 snapshot
# integrity, and drops the scratch database cleanly unless --keep-verify-db is
# specified.
#
# Refuses to overwrite a live/production database unless --force-target <db> is
# explicitly supplied.
# ==============================================================================

set -euo pipefail
umask 077

SCRIPT_NAME="$(basename "$0")"
TMP_DIR=""
CREATED_SCRATCH_DB="false"

# Defaults
PG_CONTAINER="${PG_CONTAINER:-aksarakelas-postgres}"
RESTORE_MODE="${RESTORE_MODE:-}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-5432}"
DB_USER="${DB_USER:-postgres}"
PROD_DB_NAME="${DB_NAME:-aksarakelas_db}"
VERIFY_DB_NAME="aksarakelas_restore_verify"
FORCE_TARGET_DB=""
KEEP_VERIFY_DB="false"
CHECKSUM_FILE=""
ENCRYPTED_DUMP=""

BACKUP_AGE_IDENTITY="${BACKUP_AGE_IDENTITY:-}"
BACKUP_ENCRYPTION_KEY="${BACKUP_ENCRYPTION_KEY:-}"

usage() {
  cat <<EOF
Usage: ${SCRIPT_NAME} <encrypted_dump_path> [OPTIONS]

Verify checksum, decrypt, and restore an Aksara Kelas PostgreSQL backup.
By default restores into an isolated scratch DB (${VERIFY_DB_NAME}) and drops it after verification.

Options:
  --checksum <file>       Path to .sha256 file (default: <encrypted_dump_path>.sha256)
  --container <name>      Run pg_restore/psql inside Docker container (default: aksarakelas-postgres)
  --direct                Run pg_restore/psql directly against DB_HOST:DB_PORT
  --db-user <user>        PostgreSQL user (default: ${DB_USER})
  --verify-db <name>      Scratch verification DB name (default: ${VERIFY_DB_NAME})
  --keep-verify-db        Keep the scratch verification DB after verification completes
  --force-target <db>     EXPLICITLY overwrite/restore into target DB <db> (DANGEROUS: production override)
  -h, --help              Show this help message

Required Decryption (matching archive type):
  BACKUP_AGE_IDENTITY     Path to age identity/private key file (for .dump.age)
  BACKUP_ENCRYPTION_KEY   Passphrase for openssl AES-256-CBC PBKDF2 (for .dump.enc)
EOF
}

log() {
  printf '[%s] [restore] %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"
}

die() {
  printf '[%s] [restore] ERROR: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*" >&2
  exit 1
}

validate_db_ident() {
  local ident="$1"
  [[ "${ident}" =~ ^[a-zA-Z_][a-zA-Z0-9_]*$ ]] \
    || die "Invalid PostgreSQL database identifier: '${ident}'"
}

run_psql() {
  local target_db="$1"
  shift
  if [[ "${RESTORE_MODE}" == "docker" ]]; then
    (
      docker_args=(-i)
      if [[ -n "${PGPASSWORD:-${DB_PASSWORD:-}}" ]]; then
        export PGPASSWORD="${PGPASSWORD:-${DB_PASSWORD:-}}"
        docker_args+=(-e PGPASSWORD)
      fi
      exec docker exec "${docker_args[@]}" "${PG_CONTAINER}" \
        psql -v ON_ERROR_STOP=1 -U "${DB_USER}" -d "${target_db}" "$@"
    )
  else
    PGPASSWORD="${PGPASSWORD:-${DB_PASSWORD:-}}" \
      psql -v ON_ERROR_STOP=1 -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${target_db}" "$@"
  fi
}

drop_scratch_db() {
  local db_name="$1"
  run_psql "postgres" -q -c \
    "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '${db_name}' AND pid <> pg_backend_pid();" \
    >/dev/null 2>&1 || true
  run_psql "postgres" -q -c "DROP DATABASE IF EXISTS \"${db_name}\";" >/dev/null 2>&1 || true
}

cleanup() {
  if [[ -n "${TMP_DIR}" && -d "${TMP_DIR}" ]]; then
    rm -rf "${TMP_DIR}"
  fi
  if [[ "${CREATED_SCRATCH_DB}" == "true" && "${KEEP_VERIFY_DB}" != "true" && -z "${FORCE_TARGET_DB}" ]]; then
    drop_scratch_db "${TARGET_DB}"
    CREATED_SCRATCH_DB="false"
  fi
}

trap cleanup EXIT

# Parse positional & optional arguments
while [[ $# -gt 0 ]]; do
  case "$1" in
    --checksum)
      [[ $# -ge 2 ]] || die "--checksum requires a value"
      CHECKSUM_FILE="$2"
      shift 2
      ;;
    --container)
      [[ $# -ge 2 ]] || die "--container requires a value"
      PG_CONTAINER="$2"
      RESTORE_MODE="docker"
      shift 2
      ;;
    --direct)
      RESTORE_MODE="direct"
      shift
      ;;
    --db-user)
      [[ $# -ge 2 ]] || die "--db-user requires a value"
      DB_USER="$2"
      shift 2
      ;;
    --verify-db)
      [[ $# -ge 2 ]] || die "--verify-db requires a value"
      VERIFY_DB_NAME="$2"
      shift 2
      ;;
    --keep-verify-db)
      KEEP_VERIFY_DB="true"
      shift
      ;;
    --force-target)
      [[ $# -ge 2 ]] || die "--force-target requires a database name"
      FORCE_TARGET_DB="$2"
      shift 2
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    -*)
      die "Unknown option: $1 (use --help for usage)"
      ;;
    *)
      if [[ -z "${ENCRYPTED_DUMP}" ]]; then
        ENCRYPTED_DUMP="$1"
        shift
      else
        die "Unexpected extra argument: $1"
      fi
      ;;
  esac
done

[[ -n "${ENCRYPTED_DUMP}" ]] || die "Missing required <encrypted_dump_path> argument (use --help)"
[[ -f "${ENCRYPTED_DUMP}" ]] || die "Encrypted dump file not found: ${ENCRYPTED_DUMP}"

if [[ -z "${CHECKSUM_FILE}" ]]; then
  CHECKSUM_FILE="${ENCRYPTED_DUMP}.sha256"
fi
[[ -f "${CHECKSUM_FILE}" ]] || die "Matching checksum file not found: ${CHECKSUM_FILE}"

if [[ -z "${RESTORE_MODE}" ]]; then
  if [[ -n "${PG_CONTAINER}" ]]; then
    RESTORE_MODE="docker"
  else
    RESTORE_MODE="direct"
  fi
fi

# Determine target DB & enforce production overwrite safety guard
IS_SCRATCH_MODE="true"
if [[ -n "${FORCE_TARGET_DB}" ]]; then
  TARGET_DB="${FORCE_TARGET_DB}"
  IS_SCRATCH_MODE="false"
else
  TARGET_DB="${VERIFY_DB_NAME}"
  if [[ "${TARGET_DB}" == "${PROD_DB_NAME}" || "${TARGET_DB}" == "postgres" ]]; then
    die "Refusing to overwrite database '${TARGET_DB}' without --force-target ${TARGET_DB}"
  fi
fi
validate_db_ident "${TARGET_DB}"

command -v sha256sum >/dev/null 2>&1 || die "'sha256sum' binary is required"

if [[ "${RESTORE_MODE}" == "docker" ]]; then
  command -v docker >/dev/null 2>&1 || die "'docker' binary is required in container mode"
  [[ "$(docker inspect -f '{{.State.Running}}' "${PG_CONTAINER}" 2>/dev/null || echo false)" == "true" ]] \
    || die "PostgreSQL container '${PG_CONTAINER}' is not running"
else
  command -v pg_restore >/dev/null 2>&1 || die "'pg_restore' binary is required in direct mode"
  command -v psql >/dev/null 2>&1 || die "'psql' binary is required in direct mode"
fi

# Step 1: Verify SHA-256 checksum
log "Verifying SHA-256 checksum against ${CHECKSUM_FILE}"
EXPECTED_SHA="$(awk '{print $1; exit}' "${CHECKSUM_FILE}")"
ACTUAL_SHA="$(sha256sum "${ENCRYPTED_DUMP}" | awk '{print $1}')"
if [[ -z "${EXPECTED_SHA}" || "${EXPECTED_SHA}" != "${ACTUAL_SHA}" ]]; then
  die "SHA-256 checksum verification FAILED for ${ENCRYPTED_DUMP}"
fi
log "SHA-256 checksum verified: OK"

# Step 2: Decrypt into private staging directory
TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/aksarakelas-restore.XXXXXX")"
chmod 700 "${TMP_DIR}"
PLAIN_DUMP="${TMP_DIR}/restore.dump"

DECRYPT_ENGINE=""
case "${ENCRYPTED_DUMP}" in
  *.age)
    command -v age >/dev/null 2>&1 || die "'age' binary is required to decrypt ${ENCRYPTED_DUMP}"
    [[ -n "${BACKUP_AGE_IDENTITY}" ]] || die "BACKUP_AGE_IDENTITY must point to the age private key file"
    [[ -f "${BACKUP_AGE_IDENTITY}" ]] || die "BACKUP_AGE_IDENTITY file not found: ${BACKUP_AGE_IDENTITY}"
    DECRYPT_ENGINE="age"
    age -d -i "${BACKUP_AGE_IDENTITY}" -o "${PLAIN_DUMP}" "${ENCRYPTED_DUMP}"
    ;;
  *.enc)
    command -v openssl >/dev/null 2>&1 || die "'openssl' binary is required to decrypt ${ENCRYPTED_DUMP}"
    [[ -n "${BACKUP_ENCRYPTION_KEY}" ]] || die "BACKUP_ENCRYPTION_KEY must be set to decrypt ${ENCRYPTED_DUMP}"
    DECRYPT_ENGINE="openssl"
    BACKUP_ENCRYPTION_KEY="${BACKUP_ENCRYPTION_KEY}" \
      openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 \
        -in "${ENCRYPTED_DUMP}" -out "${PLAIN_DUMP}" \
        -pass env:BACKUP_ENCRYPTION_KEY
    ;;
  *)
    die "Unrecognized encrypted archive extension (expected .dump.age or .dump.enc): ${ENCRYPTED_DUMP}"
    ;;
esac

[[ -s "${PLAIN_DUMP}" ]] || die "Decrypted dump file is empty"
DUMP_MAGIC="$(head -c 5 "${PLAIN_DUMP}" 2>/dev/null || true)"
[[ "${DUMP_MAGIC}" == "PGDMP" ]] || die "Decrypted file is not a valid PostgreSQL custom dump (missing PGDMP header)"
log "Decryption succeeded (engine=${DECRYPT_ENGINE})"

# Step 3: Prepare target database
if [[ "${IS_SCRATCH_MODE}" == "true" ]]; then
  log "Creating isolated scratch verification database: ${TARGET_DB}"
  drop_scratch_db "${TARGET_DB}"
  run_psql "postgres" -q -c "CREATE DATABASE \"${TARGET_DB}\";"
  CREATED_SCRATCH_DB="true"
else
  log "WARNING: --force-target enabled; restoring directly into database '${TARGET_DB}'"
  DB_EXISTS="$(run_psql "postgres" -tA -c "SELECT 1 FROM pg_database WHERE datname = '${TARGET_DB}';" || true)"
  if [[ "${DB_EXISTS}" != "1" ]]; then
    run_psql "postgres" -q -c "CREATE DATABASE \"${TARGET_DB}\";"
  fi
fi

# Step 4: Restore archive via pg_restore
log "Restoring archive into '${TARGET_DB}' via pg_restore"
if [[ "${RESTORE_MODE}" == "docker" ]]; then
  (
    DOCKER_EXEC_ARGS=(-i)
    if [[ -n "${PGPASSWORD:-${DB_PASSWORD:-}}" ]]; then
      export PGPASSWORD="${PGPASSWORD:-${DB_PASSWORD:-}}"
      DOCKER_EXEC_ARGS+=(-e PGPASSWORD)
    fi
    exec docker exec "${DOCKER_EXEC_ARGS[@]}" "${PG_CONTAINER}" \
      pg_restore --clean --if-exists --no-owner --no-acl -U "${DB_USER}" -d "${TARGET_DB}"
  ) < "${PLAIN_DUMP}"
else
  PGPASSWORD="${PGPASSWORD:-${DB_PASSWORD:-}}" \
    pg_restore --clean --if-exists --no-owner --no-acl \
      -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_USER}" -d "${TARGET_DB}" "${PLAIN_DUMP}"
fi

# Immediately remove plaintext dump from staging
rm -f "${PLAIN_DUMP}"

# Step 5: Verify critical tables and finalized report_cards SHA-256 snapshot integrity
log "Running post-restore integrity verification queries on '${TARGET_DB}'"
CRITICAL_TABLES=("schools" "users" "students" "report_cards" "audit_logs")
TABLE_REPORT=""
DR_FAILED="false"

for tbl in "${CRITICAL_TABLES[@]}"; do
  tbl_exists="$(run_psql "${TARGET_DB}" -tA -c \
    "SELECT CASE WHEN to_regclass('public.${tbl}') IS NOT NULL THEN '1' ELSE '0' END;")"
  if [[ "${tbl_exists}" != "1" ]]; then
    TABLE_REPORT+="  - ${tbl}: MISSING (FAIL)"$'\n'
    DR_FAILED="true"
  else
    row_count="$(run_psql "${TARGET_DB}" -tA -c "SELECT COUNT(*) FROM public.\"${tbl}\";")"
    TABLE_REPORT+="  - ${tbl}: ${row_count} rows (OK)"$'\n'
  fi
done

FINALIZED_TOTAL="N/A"
FINALIZED_INVALID="N/A"
SNAPSHOT_STATUS="FAIL"

rc_exists="$(run_psql "${TARGET_DB}" -tA -c \
  "SELECT CASE WHEN to_regclass('public.report_cards') IS NOT NULL THEN '1' ELSE '0' END;")"
if [[ "${rc_exists}" == "1" ]]; then
  FINALIZED_TOTAL="$(run_psql "${TARGET_DB}" -tA -c \
    "SELECT COUNT(*) FROM public.report_cards WHERE status = 'finalized';")"
  FINALIZED_INVALID="$(run_psql "${TARGET_DB}" -tA -c \
    "SELECT COUNT(*) FROM public.report_cards
     WHERE status = 'finalized'
       AND (
         snapshot IS NULL
         OR snapshot = '{}'::jsonb
         OR snapshot = 'null'::jsonb
         OR COALESCE(LENGTH(TRIM(snapshot_hash)), 0) <> 64
         OR snapshot_hash !~ '^[0-9a-fA-F]{64}$'
       );")"
  if [[ "${FINALIZED_INVALID}" == "0" ]]; then
    SNAPSHOT_STATUS="OK"
  else
    SNAPSHOT_STATUS="FAIL (${FINALIZED_INVALID} finalized rows have missing/invalid snapshot or SHA-256 hash)"
    DR_FAILED="true"
  fi
fi

# Step 6: Cleanup scratch DB (unless --keep-verify-db or --force-target)
CLEANUP_NOTE="retained (--force-target)"
if [[ "${IS_SCRATCH_MODE}" == "true" ]]; then
  if [[ "${KEEP_VERIFY_DB}" == "true" ]]; then
    CLEANUP_NOTE="retained (--keep-verify-db)"
  else
    drop_scratch_db "${TARGET_DB}"
    CREATED_SCRATCH_DB="false"
    CLEANUP_NOTE="dropped (${TARGET_DB})"
  fi
fi

# Step 7: Concise DR Verification Report
printf '\n================ AKSARA KELAS DR RESTORE REPORT ================\n'
printf 'Archive           : %s\n' "$(basename "${ENCRYPTED_DUMP}")"
printf 'Checksum (SHA256) : PASS\n'
printf 'Decryption        : PASS (%s)\n' "${DECRYPT_ENGINE}"
printf 'Target Database   : %s (%s)\n' "${TARGET_DB}" "$([[ "${IS_SCRATCH_MODE}" == "true" ]] && echo "scratch-verify" || echo "force-target")"
printf 'Critical Tables   :\n%s' "${TABLE_REPORT}"
printf 'Snapshot Integrity: %s (finalized=%s, invalid=%s)\n' "${SNAPSHOT_STATUS}" "${FINALIZED_TOTAL}" "${FINALIZED_INVALID}"
printf 'Scratch DB Cleanup: %s\n' "${CLEANUP_NOTE}"
if [[ "${DR_FAILED}" == "true" ]]; then
  printf 'DR_RESULT         : FAIL\n'
  printf '================================================================\n'
  exit 1
else
  printf 'DR_RESULT         : PASS\n'
  printf '================================================================\n'
fi
