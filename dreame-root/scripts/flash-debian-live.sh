#!/usr/bin/env bash
# flash-debian-live.sh — Download Debian 13 Live (KDE) and flash to SD card
#
# Usage: sudo ./flash-debian-live.sh [--device /dev/sdX] [--skip-download]
#
# Requirements: wget (or curl), dd, lsblk, sha256sum
# Optional:     pv (for progress bar during flash)
#
# The Valetudo rooting guide requires "a fresh copy of Debian 13 Live with a GUI
# (e.g. KDE)".  This script automates the tedious fetch-and-flash step.

set -euo pipefail

# ---------------------------------------------------------------------------
# Configuration
# ---------------------------------------------------------------------------
DEBIAN_VERSION="13.0.0"
ARCH="amd64"
FLAVOUR="kde"
ISO_NAME="debian-live-${DEBIAN_VERSION}-${ARCH}-${FLAVOUR}.iso"

# Primary: official stable release mirror
BASE_URL="https://cdimage.debian.org/debian-cd/current-live/${ARCH}/iso-hybrid"
# Fallback: testing snapshot (used before Trixie is released as stable)
TESTING_URL="https://cdimage.debian.org/cdimage/weekly-live-builds/${ARCH}/iso-hybrid"

DEST_DIR="${HOME}/Downloads"
ISO_PATH="${DEST_DIR}/${ISO_NAME}"
CHECKSUM_FILE="${DEST_DIR}/SHA256SUMS"

# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------
die()  { echo "ERROR: $*" >&2; exit 1; }
info() { echo "==> $*"; }
warn() { echo "WARN: $*" >&2; }

require() {
    command -v "$1" >/dev/null 2>&1 || die "'$1' not found. Install it first (apt install $2)."
}

confirm() {
    local prompt="$1"
    local answer
    printf "%s [yes/NO] " "$prompt"
    read -r answer
    [[ "$answer" == "yes" ]] || die "Aborted by user."
}

human_size() {
    # print file size in human-readable form
    du -h "$1" 2>/dev/null | cut -f1
}

# ---------------------------------------------------------------------------
# Argument parsing
# ---------------------------------------------------------------------------
TARGET_DEVICE=""
SKIP_DOWNLOAD=0

while [[ $# -gt 0 ]]; do
    case "$1" in
        --device|-d)  TARGET_DEVICE="$2"; shift 2 ;;
        --skip-download) SKIP_DOWNLOAD=1; shift ;;
        --help|-h)
            grep '^#' "$0" | head -10 | sed 's/^# \?//'
            exit 0
            ;;
        *) die "Unknown option: $1" ;;
    esac
done

# ---------------------------------------------------------------------------
# Preflight checks
# ---------------------------------------------------------------------------
[[ "$(id -u)" -eq 0 ]] || die "Run as root: sudo $0 $*"

require lsblk util-linux
require dd coreutils
require sha256sum coreutils

mkdir -p "${DEST_DIR}"

# ---------------------------------------------------------------------------
# Step 1: Download the ISO (unless --skip-download and file already present)
# ---------------------------------------------------------------------------
if [[ "$SKIP_DOWNLOAD" -eq 1 && -f "$ISO_PATH" ]]; then
    info "Skipping download — using existing ${ISO_PATH} ($(human_size "$ISO_PATH"))"
else
    SKIP_DOWNLOAD=0

    # Choose downloader
    if command -v wget >/dev/null 2>&1; then
        DOWNLOADER="wget"
    elif command -v curl >/dev/null 2>&1; then
        DOWNLOADER="curl"
    else
        die "Neither wget nor curl is installed. Run: apt install wget"
    fi

    # Try stable release first, fall back to weekly testing builds
    ISO_URL="${BASE_URL}/${ISO_NAME}"
    SUMS_URL="${BASE_URL}/SHA256SUMS"

    info "Attempting download from stable release mirror..."

    download_file() {
        local url="$1" dest="$2"
        if [[ "$DOWNLOADER" == "wget" ]]; then
            wget --continue --show-progress -q -O "$dest" "$url"
        else
            curl -L --progress-bar -C - -o "$dest" "$url"
        fi
    }

    # Probe whether the stable ISO exists (HEAD request)
    probe_url() {
        if [[ "$DOWNLOADER" == "wget" ]]; then
            wget -q --spider "$1" 2>/dev/null
        else
            curl -s -o /dev/null -w "%{http_code}" --head "$1" | grep -q "^2"
        fi
    }

    if ! probe_url "${ISO_URL}"; then
        warn "Stable ISO not found at ${ISO_URL}"
        warn "Falling back to weekly testing builds (Debian Trixie may not be released yet)."

        # List available ISOs on the testing mirror and pick KDE
        TESTING_ISO_URL="${TESTING_URL}/${ISO_NAME}"
        if ! probe_url "${TESTING_ISO_URL}"; then
            # The exact version string may differ — try to find it dynamically
            warn "Exact filename ${ISO_NAME} not found; trying to discover latest testing ISO..."
            if command -v wget >/dev/null 2>&1; then
                DISCOVERED=$(wget -q -O- "${TESTING_URL}/" \
                    | grep -oP "debian-live-[0-9]+\.[0-9]+\.[0-9]+-${ARCH}-${FLAVOUR}\.iso" \
                    | sort -V | tail -1 || true)
            else
                DISCOVERED=$(curl -s "${TESTING_URL}/" \
                    | grep -oP "debian-live-[0-9]+\.[0-9]+\.[0-9]+-${ARCH}-${FLAVOUR}\.iso" \
                    | sort -V | tail -1 || true)
            fi
            if [[ -n "$DISCOVERED" ]]; then
                ISO_NAME="$DISCOVERED"
                ISO_PATH="${DEST_DIR}/${ISO_NAME}"
                TESTING_ISO_URL="${TESTING_URL}/${ISO_NAME}"
                info "Discovered: ${ISO_NAME}"
            else
                die "Could not find a Debian 13 Live ${FLAVOUR^^} ISO on either mirror. " \
                    "Download it manually from https://cdimage.debian.org/ and re-run with --skip-download."
            fi
        fi

        ISO_URL="${TESTING_ISO_URL}"
        SUMS_URL="${TESTING_URL}/SHA256SUMS"
    fi

    info "Downloading ${ISO_NAME} ..."
    info "  Source : ${ISO_URL}"
    info "  Dest   : ${ISO_PATH}"
    download_file "${ISO_URL}" "${ISO_PATH}"
    info "Download complete ($(human_size "$ISO_PATH"))."

    # Download checksum file
    info "Downloading SHA256SUMS..."
    download_file "${SUMS_URL}" "${CHECKSUM_FILE}"
fi

# ---------------------------------------------------------------------------
# Step 2: Verify checksum
# ---------------------------------------------------------------------------
info "Verifying SHA256 checksum..."
ISO_BASENAME="$(basename "$ISO_PATH")"
EXPECTED_SUM=$(grep "[[:space:]]${ISO_BASENAME}$" "${CHECKSUM_FILE}" | awk '{print $1}')

if [[ -z "$EXPECTED_SUM" ]]; then
    warn "No checksum found for ${ISO_BASENAME} in ${CHECKSUM_FILE}."
    warn "Skipping verification — proceed at your own risk."
else
    ACTUAL_SUM=$(sha256sum "${ISO_PATH}" | awk '{print $1}')
    if [[ "$ACTUAL_SUM" == "$EXPECTED_SUM" ]]; then
        info "Checksum OK (${ACTUAL_SUM:0:16}...)."
    else
        die "Checksum MISMATCH!\n  Expected: ${EXPECTED_SUM}\n  Got:      ${ACTUAL_SUM}\nDelete ${ISO_PATH} and try again."
    fi
fi

# ---------------------------------------------------------------------------
# Step 3: Choose target SD card device
# ---------------------------------------------------------------------------
info ""
info "Available block devices:"
echo ""
lsblk -o NAME,SIZE,TYPE,TRAN,VENDOR,MODEL,MOUNTPOINTS \
    | grep -v "^loop" \
    | sed 's/^/  /'
echo ""

if [[ -z "$TARGET_DEVICE" ]]; then
    printf "Enter the SD card device to flash (e.g. /dev/sdb, /dev/mmcblk0): "
    read -r TARGET_DEVICE
fi

# Normalise: allow "sdb" as well as "/dev/sdb"
[[ "$TARGET_DEVICE" == /dev/* ]] || TARGET_DEVICE="/dev/${TARGET_DEVICE}"

[[ -b "$TARGET_DEVICE" ]] || die "${TARGET_DEVICE} is not a valid block device."

# Refuse to flash the root filesystem's device
ROOT_DEV=$(lsblk -no PKNAME "$(findmnt -n -o SOURCE /)" 2>/dev/null | head -1)
ROOT_DEV_PATH="/dev/${ROOT_DEV}"
if [[ "$TARGET_DEVICE" == "$ROOT_DEV_PATH"* ]]; then
    die "Refusing to flash to ${TARGET_DEVICE} — it appears to contain the running root filesystem!"
fi

DEVICE_INFO=$(lsblk -no SIZE,MODEL "$TARGET_DEVICE" 2>/dev/null | head -1 | xargs)
ISO_SIZE=$(du -h "$ISO_PATH" | cut -f1)

echo ""
warn "*** DESTRUCTIVE OPERATION — ALL DATA ON ${TARGET_DEVICE} WILL BE LOST ***"
info "  Device : ${TARGET_DEVICE}  (${DEVICE_INFO})"
info "  Image  : ${ISO_PATH}  (${ISO_SIZE})"
echo ""
confirm "Type 'yes' to confirm and flash ${TARGET_DEVICE}"

# ---------------------------------------------------------------------------
# Step 4: Unmount any mounted partitions on the target
# ---------------------------------------------------------------------------
info "Unmounting any mounted partitions on ${TARGET_DEVICE}..."
# Find all partitions of the target device and unmount them
while IFS= read -r partition; do
    mountpoint=$(lsblk -no MOUNTPOINTS "$partition" 2>/dev/null | grep -v '^$' | head -1)
    if [[ -n "$mountpoint" ]]; then
        info "  Unmounting ${partition} from ${mountpoint}"
        umount "$partition" || warn "  Could not unmount ${partition} (may already be unmounted)"
    fi
done < <(lsblk -lno NAME "$TARGET_DEVICE" | tail -n +2 | sed "s|^|/dev/|")

# ---------------------------------------------------------------------------
# Step 5: Flash
# ---------------------------------------------------------------------------
info "Flashing ${ISO_BASENAME} to ${TARGET_DEVICE}..."

if command -v pv >/dev/null 2>&1; then
    ISO_BYTES=$(stat -c%s "$ISO_PATH")
    pv -s "$ISO_BYTES" "$ISO_PATH" | dd of="$TARGET_DEVICE" bs=4M conv=fsync status=none
else
    dd if="$ISO_PATH" of="$TARGET_DEVICE" bs=4M conv=fsync status=progress
fi

sync
info "Sync complete."

# ---------------------------------------------------------------------------
# Done
# ---------------------------------------------------------------------------
echo ""
info "SUCCESS — Debian 13 Live (${FLAVOUR^^}) has been written to ${TARGET_DEVICE}."
info ""
info "Next steps:"
info "  1. Safely eject the SD card: eject ${TARGET_DEVICE}"
info "  2. Insert the SD card and boot your machine from it."
info "  3. Once booted into the Debian 13 Live desktop, follow the Valetudo"
info "     rooting guide and run the dreame-root tool."
info ""
info "  Valetudo docs: https://valetudo.cloud/pages/installation/dreame.html"
