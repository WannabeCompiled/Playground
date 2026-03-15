#!/bin/sh
# post-root-diagnostic.sh — Runs ON the robot via SSH (busybox/ash)
# Checks Valetudo health, known issues, and system status.

set -e

OK="[ OK ]"
WARN="[WARN]"
FAIL="[FAIL]"

echo "═══════════════════════════════════════════"
echo " Dreame X40 Ultra — Post-Root Diagnostic"
echo "═══════════════════════════════════════════"
echo ""

# 1. Valetudo binary exists
if [ -x /data/valetudo ]; then
    echo "$OK Valetudo binary exists and is executable"
else
    echo "$FAIL Valetudo binary not found or not executable at /data/valetudo"
fi

# 2. Valetudo process running
if ps | grep -v grep | grep -q valetudo; then
    pid=$(ps | grep -v grep | grep valetudo | awk '{print $1}' | head -1)
    echo "$OK Valetudo process running (PID: $pid)"
else
    echo "$FAIL Valetudo process is not running"
fi

# 3. Postboot script
if [ -x /data/_root_postboot.sh ]; then
    echo "$OK Postboot script exists and is executable"
else
    echo "$WARN Postboot script missing or not executable at /data/_root_postboot.sh"
fi

# 4. Device ID check (negative = problem)
DID_FILE="/mnt/private/ULI/factory/did.txt"
if [ -f "$DID_FILE" ]; then
    did=$(cat "$DID_FILE" | tr -d '[:space:]')
    case "$did" in
        -*)
            echo "$WARN Negative device ID detected: $did"
            echo "       This breaks miio auto-detection. See rooting guide for fix."
            ;;
        *)
            echo "$OK Device ID: $did"
            ;;
    esac
else
    echo "$WARN Device ID file not found: $DID_FILE"
fi

# 5. Wi-Fi status
if ip addr show wlan0 2>/dev/null | grep -q "inet "; then
    ip_addr=$(ip addr show wlan0 | grep "inet " | awk '{print $2}')
    echo "$OK Wi-Fi connected: $ip_addr"
else
    echo "$WARN Wi-Fi not connected on wlan0"
fi

# wpa_supplicant
if ps | grep -v grep | grep -q wpa_supplicant; then
    echo "$OK wpa_supplicant is running"
else
    echo "$WARN wpa_supplicant is not running"
fi

# 6. Disk usage
echo ""
echo "── Disk Usage ──"
df -h /data 2>/dev/null || echo "$WARN Could not read /data disk usage"
echo ""

# 7. Firmware info
echo "── Firmware Info ──"
if [ -f /etc/os-release ]; then
    cat /etc/os-release
elif [ -f /etc/dustbuilder_version ]; then
    cat /etc/dustbuilder_version
else
    echo "No firmware version file found"
fi

echo ""
echo "═══════════════════════════════════════════"
echo " Diagnostic complete"
echo "═══════════════════════════════════════════"
