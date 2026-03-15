# Dreame X40 Ultra — Valetudo Rooting: Full Context & Automation Plan

## Purpose of This Document

This document provides complete context for automating the preparation, guided rooting, and post-root setup of a Dreame X40 Ultra vacuum robot with Valetudo, using the dustcloud/fastboot method. It is intended as an attachment for Claude Code to generate all necessary scripts, tooling, and documentation.

-----

## 1. Robot & Environment Details

- **Robot model:** Dreame X40 Ultra (also sold as “Dreame X40 Ultra Complete”)
- **Valetudo binary architecture:** `aarch64`
- **Secure boot:** Yes (must be defeated during rooting)
- **Rooting method:** Fastboot (FEL-based, via Allwinner SoC debug mode using `sunxi-tools`)
- **SoC RAM type:** DDR4 (use `fsbl_ddr4.bin`, NOT ddr3)
- **Host OS:** Debian 13 Live (KDE) booted from USB — ephemeral environment, everything in RAM
- **Host hardware:** x86_64 laptop/desktop running natively (NOT a VM — USB timing issues with VMs)

## 2. Known Post-Root Issues for X40 Ultra

These are documented gotchas that scripts should check for and help resolve:

### Wi-Fi connectivity after rooting

The robot may refuse to stay connected to home Wi-Fi. Fix:

```bash
rm -f /data/config/miio/wifi.conf /data/config/wifi/wpa_supplicant.conf /var/run/wpa_supplicant.conf
dreame_release.na -c 9 -i ap_info -m " "
reboot
```

Then reconfigure Wi-Fi via Valetudo web UI.

### Negative deviceId (robots manufactured ~Aug 2025+)

Dreame switched to negative deviceIds which break miio auto-detection. Since it’s March 2026, this robot likely has this issue. Fix:

1. Check `/mnt/private/ULI/factory/did.txt` — if negative, proceed
1. `mount -o remount,rw /mnt/private`
1. Backup: `cp /mnt/private/ULI/factory/did.txt /mnt/private/ULI/factory/did_orig.txt && sync`
1. Edit to make positive: `nano /mnt/private/ULI/factory/did.txt`
1. `rm /data/config/miio/device.conf`
1. `reboot`

-----

## 3. Complete Rooting Procedure Reference

### Phase 0: Factory Reset

If the robot was ever connected to the Dreame app or any cloud service, factory-reset first: press and hold “reset” button next to Wi-Fi LED until the robot speaks. If only physical buttons were used (no cloud/app), this can be skipped.

### Phase 1: Recon (Gather config value & data samples)

**Prerequisites:**

- `sunxi-tools` installed (tested with 1.4.2+git20240825)
- `fastboot` installed (from android-sdk-platform-tools or equivalent)
- Stage1 FEL package downloaded from: `https://builder.dontvacuum.me/nextgen/dust-fel-mr813.tar.gz`
- Unpacked to get: `payload.bin`, `fsbl_ddr4.bin`, `fsbl_ddr3.bin`

**Physical steps to enter FEL mode:**

1. Plug breakout PCB into robot debug connector
1. Ensure USB OTG ID Jumper is **NOT** set
1. Plug USB cable into breakout PCB Micro USB port (don’t connect to laptop yet)
1. Press and hold PCB button
1. While holding PCB button, also press and hold robot power button
1. After 5 seconds, release robot power button (keep holding PCB button)
1. Hold PCB button for 3 more seconds, then release
1. Robot button LEDs should pulse
1. Now plug USB cable into laptop

**Commands (all as root via `sudo -i`):**

```bash
# Verify FEL connection
sunxi-fel ver

# Push FSBL (X40 Ultra = DDR4)
sunxi-fel write 0x28000 fsbl_ddr4.bin
sunxi-fel exe 0x28000
sleep 5

# Push payload to enter fastboot
sunxi-fel write 0x4a000000 payload.bin
sunxi-fel exe 0x4a000000
# Wait a few seconds...

# Verify fastboot
fastboot devices

# Check dust version
fastboot getvar dustversion

# GET CONFIG VALUE (save this permanently!)
fastboot getvar config
# Example output: config: 836064ae31f4806c844f708ab8398367

# Sample data (~400MB each, ~1.2GB total)
fastboot get_staged dustx100.bin
# Verify: du -h dustx100.bin (should be ~400MB)

fastboot oem stage1
fastboot get_staged dustx101.bin
# Verify: du -h dustx101.bin (should be ~400MB)

fastboot oem stage2
fastboot get_staged dustx102.bin
# Verify: du -h dustx102.bin (should be ~400MB)

# Package samples
zip dreame_x40ultra_samples.zip dustx100.bin dustx101.bin dustx102.bin
# Verify: du -h dreame_x40ultra_samples.zip (should be ~1.2GB)
```

**After recon:** Hold power button 15 seconds to turn off robot. Unplug USB.

**Note:** Hardware watchdog may reboot robot mid-recon. This is harmless at this stage — just re-enter FEL mode and continue where you left off.

### Dustbuilder firmware build

- Go to https://builder.dontvacuum.me
- Select robot model (Dreame X40 Ultra)
- Enter config value from recon
- Select “Create FEL image (for initial rooting via USB)”
- Wait for email with download link
- If config value is rejected: upload samples zip to https://check.builder.dontvacuum.me/ and wait for developer support (could take days/weeks)

### Phase 2: Flash Rooted Firmware

**CRITICAL: 160-second watchdog timer.** Once in fastboot, you have ~160 seconds to complete all flash commands before the watchdog reboots, potentially soft-bricking the device. Pre-stage all commands for copy-paste.

**Preparation:**

- Download and unpack `dreame.vacuum.rxxxx_xxxx_fel_ng.zip` from dustbuilder
- Copy content of `check.txt` from the zip
- The zip contains its own `fsbl.bin` and `payload.bin` — use THESE, not the stage1 ones

**Enter FEL mode again** (same physical procedure as Phase 1)

```bash
# Use fsbl.bin FROM THE ZIP
sunxi-fel write 0x28000 fsbl.bin
sunxi-fel exe 0x28000
sleep 5

# Use payload.bin FROM THE ZIP
sunxi-fel write 0x4a000000 payload.bin
sunxi-fel exe 0x4a000000
# Wait a few seconds, then verify:
fastboot devices
```

**Flash sequence (must complete within ~160s):**

```bash
fastboot getvar config
fastboot oem dust <VALUE_FROM_CHECK_TXT>
# MUST return OKAY. If not, DO NOT PROCEED.

fastboot oem prep
# MUST return OKAY. If not, DO NOT PROCEED.

fastboot flash toc1 toc1.img
# MUST return OKAY. If not, DO NOT PROCEED.

fastboot flash boot1 boot.img
fastboot flash rootfs1 rootfs.img
fastboot flash boot2 boot.img
fastboot flash rootfs2 rootfs.img
# "Invalid sparse file format at header magic" warning is OK to ignore
# But all commands MUST return OKAY.

fastboot reboot
```

If robot boots normally → rooting succeeded.

### Phase 3: Install Valetudo

**Prerequisites:**

- `valetudo-helper-httpbridge` binary for linux-amd64
- `valetudo` binary (aarch64 version, renamed from `valetudo-aarch64` to `valetudo`)
- Robot is now creating a Wi-Fi AP

**Steps:**

1. Connect laptop Wi-Fi to robot’s AP
1. Start httpbridge: `./valetudo-helper-httpbridge-amd64`
1. Verify httpbridge is listening on 192.168.5.x range
1. Copy `valetudo` binary to httpbridge’s `www/` directory
1. SSH into robot: `ssh -i ./your/keyfile root@192.168.5.1` (key comes from dustbuilder)

**Backup (CRITICAL — do before anything else):**

```bash
# On the robot via SSH:
tar cvf /tmp/backup.tar /mnt/private/ /mnt/misc/

# Upload to laptop via httpbridge:
curl -X POST http://192.168.5.101:1337/upload -F 'file=@/tmp/backup.tar'
# Verify backup.tar has non-zero size in www/uploads/
```

**Install Valetudo:**

```bash
# On the robot via SSH:
wget http://192.168.5.101:1337/valetudo
mv /tmp/valetudo /data/valetudo
chmod +x /data/valetudo
cp /misc/_root_postboot.sh.tpl /data/_root_postboot.sh
chmod +x /data/_root_postboot.sh
reboot
```

### Post-root: Join home Wi-Fi

Connect to robot’s Wi-Fi AP, open `http://192.168.5.1` in browser, use Valetudo UI to configure home Wi-Fi. On Android, disable mobile data first.

-----

## 4. Implementation Decision: Go CLI

### Why Go instead of bash

This project was evaluated for bash (collection of shell scripts with shared libraries) vs. a Go CLI binary. **Go was chosen** for these reasons:

1. **Error handling safety.** Bash `set -e` is notoriously unreliable — it doesn’t catch errors in pipelines, subshells, or conditionals consistently. When a missed error can brick a €1500 robot, Go’s explicit `if err != nil` gates around every `fastboot` call are a critical safety upgrade.
1. **Structured state management.** Workspace state (config value, phase completion, timestamps, file checksums) maps to a Go struct serialized as JSON. This replaces janky `source config.env` and marker files with typed, atomic read/write operations.
1. **Subprocess execution.** `os/exec` provides clean stdout/stderr separation, proper exit code handling, and timeout support via `context.Context`. The 160-second Phase 2 watchdog can be modeled as a context deadline with a 120-second warning — bash cannot do this elegantly.
1. **Cross-compilation.** Build on any machine with `GOOS=linux GOARCH=amd64 go build`, copy the single binary to the Debian Live USB. Zero runtime dependencies on the live environment (beyond `sunxi-tools` and `fastboot` which are external tools regardless).
1. **Testability.** Output parsing logic (fastboot OKAY detection, file size validation, config value handling) can be unit tested. Bash scripts are effectively untestable.
1. **Maintainability.** The owner is an experienced Go developer. Complex bash tends to rot; Go is the natural long-term home for this tooling.

### What stays as shell

**`post-root-diagnostic.sh`** — This runs ON the robot, which is a minimal embedded Linux with busybox/ash. Cross-compiling a Go binary for the robot’s aarch64 just for a diagnostic is overkill. This stays as a simple POSIX shell script that gets SCP’d to the robot.

-----

## 5. Automation Plan

### CLI command structure

The CLI is a single binary called `dreame-root` with subcommands following the natural rooting phases:

```
dreame-root prep              # Phase 0: Install deps, download files, set up workspace
dreame-root recon             # Phase 1: Guided FEL + fastboot recon
dreame-root flash <zip-path>  # Phase 2: Guided firmware flash (the dangerous one)
dreame-root install           # Phase 3: Guided Valetudo installation
dreame-root snapshot <dest>   # Copy workspace to external storage
dreame-root status            # Show workspace state, completed phases, config values
```

### What `prep` fully automates

These are safe, idempotent, and don’t touch the robot:

1. **System checks:** running as root, not in VM, USB controllers available
1. **Package installation:** `sunxi-tools`, `fastboot` (android-sdk-platform-tools), `zip`, `unzip`, `wget`, `curl`, `openssh-client`
1. **Tool version verification:** sunxi-fel version, fastboot version
1. **Workspace directory creation:** structured layout
1. **Downloads:** stage1 FEL package (+ unpack), valetudo-helper-httpbridge (linux-amd64), Valetudo binary (aarch64, renamed to `valetudo`)
1. **USB permission setup:** udev rules for Allwinner FEL device (1f3a:efe8) and Android fastboot (18d1:d00d), udev reload
1. **Workspace README generation** with timestamps and URLs

### What `recon` does (guided interactive)

Human-in-the-loop with validation gates:

1. Displays physical FEL entry instructions, waits for user confirmation
1. Verifies `sunxi-fel ver` (retry prompt if failed)
1. Executes FEL→fastboot boot sequence (fsbl_ddr4.bin → sleep 5 → payload.bin)
1. Verifies fastboot connection via `fastboot devices`
1. Captures config value from `fastboot getvar config`, saves to workspace state
1. Runs all three data sampling stages with size verification (~400MB each)
1. Packages samples zip
1. Reminds user to power off robot and submit dustbuilder job
1. Prints dustbuilder URL with instructions on what to select

### What `flash` does (guided interactive, safety-critical)

Maximum caution, hard abort on any failure:

1. Validates workspace state (recon must be complete)
1. Unpacks and verifies dustbuilder zip contents (check.txt, toc1.img, boot.img, rootfs.img, fsbl.bin, payload.bin)
1. Reads check.txt value, cross-references config value from workspace state
1. Displays complete command preview with actual values
1. Runs interactive pre-flight checklist (robot docked? charging? USB ready? OTG jumper NOT set?)
1. Displays point-of-no-return warning, requires explicit typed confirmation (not just Enter)
1. Guides through physical FEL entry, verifies `sunxi-fel ver`
1. Executes FEL boot using ZIP’s fsbl.bin and payload.bin
1. Verifies fastboot connection
1. Executes flash sequence — each command individually verified for “OKAY”:
- `fastboot getvar config`
- `fastboot oem dust <check_value>` — **HARD ABORT if not OKAY**
- `fastboot oem prep` — **HARD ABORT if not OKAY**
- `fastboot flash toc1 toc1.img` — **HARD ABORT if not OKAY**
- `fastboot flash boot1 boot.img`
- `fastboot flash rootfs1 rootfs.img`
- `fastboot flash boot2 boot.img`
- `fastboot flash rootfs2 rootfs.img`
1. On success: `fastboot reboot`
1. Starts a countdown timer showing elapsed time against the 160s watchdog, with warning at 120s

### What `install` does (guided interactive)

1. Guides user to switch Wi-Fi to robot’s AP
1. Starts httpbridge in background (managed subprocess with cleanup on exit)
1. Copies valetudo binary to httpbridge www/ directory
1. Tests connectivity to 192.168.5.1
1. Displays SSH command and backup commands for user to execute on robot
1. Waits for user to confirm backup upload, verifies backup file exists and is non-zero
1. Displays Valetudo install commands for user to run on robot
1. Runs post-install checks: negative deviceId detection, Wi-Fi fix command

### Additional tooling

1. **`snapshot`** — rsync workspace to mounted external drive with progress and verification
1. **`status`** — pretty-print workspace state: completed phases, config value, timestamps, file inventory
1. **`post-root-diagnostic.sh`** — POSIX shell script (not Go) that runs on the robot via SSH, checks Valetudo status, deviceId, Wi-Fi, disk space, firmware version

-----

## 6. Project Structure

```
dreame-root/
├── go.mod
├── go.sum
├── main.go                            # CLI entrypoint, cobra/subcommand setup
├── cmd/
│   ├── prep.go                        # `dreame-root prep`
│   ├── recon.go                       # `dreame-root recon`
│   ├── flash.go                       # `dreame-root flash`
│   ├── install.go                     # `dreame-root install`
│   ├── snapshot.go                    # `dreame-root snapshot`
│   └── status.go                      # `dreame-root status`
├── internal/
│   ├── workspace/
│   │   ├── workspace.go               # Workspace path management, directory creation
│   │   └── state.go                   # JSON state file (config value, phases, timestamps)
│   ├── exec/
│   │   ├── runner.go                  # Subprocess execution with logging, timeout, output capture
│   │   ├── fastboot.go                # Fastboot-specific: run command, parse OKAY, hard abort
│   │   └── fel.go                     # sunxi-fel specific: verify, push, execute
│   ├── download/
│   │   └── download.go                # HTTP downloads with progress bar, size verification
│   ├── safety/
│   │   ├── checks.go                  # Root check, VM detection, USB controller check
│   │   ├── preflight.go               # Interactive pre-flight checklist
│   │   └── confirm.go                 # Typed confirmation prompts (not just y/N)
│   ├── ui/
│   │   ├── printer.go                 # Colored output: info, warn, error, success, header, banner
│   │   ├── progress.go                # Progress bars for downloads and data transfers
│   │   └── timer.go                   # Countdown/elapsed timer for watchdog display
│   └── logger/
│       └── logger.go                  # Tee to terminal + timestamped log file
├── scripts/
│   └── post-root-diagnostic.sh        # POSIX shell, runs ON the robot (not Go)
├── Makefile                           # Build targets including cross-compile
└── README.md                          # Project README with build and usage instructions
```

### Workspace directory (created at runtime by `dreame-root prep`)

```
~/dreame-workspace/                    # Default, overridable with --workspace flag
├── state.json                         # Structured workspace state
├── logs/                              # Timestamped logs of every operation
│   └── 2026-03-15T14-30-00.log
├── stage1/                            # Stage1 FEL package contents
│   ├── payload.bin
│   ├── fsbl_ddr4.bin
│   └── fsbl_ddr3.bin
├── samples/                           # Recon data
│   ├── dustx100.bin
│   ├── dustx101.bin
│   ├── dustx102.bin
│   └── dreame_x40ultra_samples.zip
├── dustbuilder/                       # Dustbuilder firmware zip contents (populated by `flash`)
│   ├── check.txt
│   ├── toc1.img
│   ├── boot.img
│   ├── rootfs.img
│   ├── fsbl.bin
│   └── payload.bin
├── valetudo/                          # Valetudo binary and httpbridge
│   ├── valetudo                       # aarch64 binary
│   └── valetudo-helper-httpbridge     # linux-amd64 binary
├── backups/                           # Robot backups
│   └── backup.tar                     # /mnt/private + /mnt/misc from robot
└── README.md                          # Auto-generated quick reference
```

### state.json schema

```json
{
  "robot_model": "dreame.vacuum.r2338",
  "config_value": "836064ae31f4806c844f708ab8398367",
  "dust_version": "2024.12.00",
  "phases": {
    "prep":    {"completed": true,  "timestamp": "2026-03-15T14:30:00Z"},
    "recon":   {"completed": true,  "timestamp": "2026-03-15T15:10:00Z"},
    "flash":   {"completed": false, "timestamp": null},
    "install": {"completed": false, "timestamp": null}
  },
  "files": {
    "samples_zip":  {"path": "samples/dreame_x40ultra_samples.zip", "size": 1258291200, "sha256": "abc123..."},
    "backup_tar":   {"path": "backups/backup.tar", "size": 0, "sha256": ""},
    "check_value":  ""
  },
  "tool_versions": {
    "sunxi_fel": "1.4.2",
    "fastboot": "34.0.5"
  }
}
```

-----

## 7. Safety Rules

These are non-negotiable and must be enforced throughout the codebase:

1. **Never proceed after a failed fastboot command.** The `fastboot.go` runner must parse combined stdout+stderr for “OKAY”. Any other result = return error, caller must abort. No fallthrough.
1. **Never auto-retry failed FEL/fastboot operations.** Always return control to the user for physical re-entry of FEL mode.
1. **Always verify file sizes** after downloads and data sampling (dustx10x.bin should be ~380-420MB each).
1. **Always create backups before modifying anything** on the robot.
1. **Always log everything** with timestamps — every exec call, its arguments, its stdout, stderr, exit code, and duration.
1. **Always run as root** — check at startup, refuse to continue if not root (needed for USB device access).
1. **The flash sequence in Phase 2 must be treated as atomic** — either all commands succeed or abort immediately. After `fastboot flash toc1` (secure boot defeat), the boot/rootfs flashes MUST follow. The code structure should make it impossible to skip these.
1. **Phase completion must only be recorded AFTER successful completion** of the entire phase.
1. **Typed confirmation for destructive operations.** Phase 2 flash should require the user to type a specific word (e.g., “FLASH”) not just press Enter or type “y”.
1. **Watchdog timer visibility.** During Phase 2, display elapsed time since entering fastboot so the user can see how much of the ~160s budget remains.

-----

## 8. URL Reference

|Resource                     |URL                                                                         |
|-----------------------------|----------------------------------------------------------------------------|
|Valetudo supported robots    |https://valetudo.cloud/pages/general/supported-robots.html                  |
|Dreame fastboot rooting guide|https://valetudo.cloud/pages/installation/dreame.html#fastboot              |
|Getting started (post-root)  |https://valetudo.cloud/pages/general/getting-started.html                   |
|Dustbuilder                  |https://builder.dontvacuum.me                                               |
|Stage1 FEL package           |https://builder.dontvacuum.me/nextgen/dust-fel-mr813.tar.gz                 |
|Config check upload          |https://check.builder.dontvacuum.me/                                        |
|Valetudo releases            |https://github.com/Hypfer/Valetudo/releases/latest                          |
|Valetudo httpbridge          |https://github.com/Hypfer/valetudo-helper-httpbridge                        |
|Dreame breakout PCB          |https://github.com/Hypfer/valetudo-dreameadapter                            |
|Valetudo aarch64 binary      |https://github.com/Hypfer/Valetudo/releases/latest/download/valetudo-aarch64|

-----

## 9. Go Dependencies

Recommended libraries (all well-maintained, minimal dependency trees):

|Library                                                       |Purpose                                           |
|--------------------------------------------------------------|--------------------------------------------------|
|`github.com/spf13/cobra`                                      |CLI subcommand framework                          |
|`github.com/schollz/progressbar/v3`                           |Terminal progress bars for downloads and transfers|
|`github.com/fatih/color`                                      |Cross-platform colored terminal output            |
|Standard library `os/exec`                                    |Subprocess execution                              |
|Standard library `context`                                    |Timeouts and cancellation                         |
|Standard library `encoding/json`                              |State serialization                               |
|Standard library `net/http`                                   |Downloads                                         |
|Standard library `archive/tar`, `compress/gzip`, `archive/zip`|Archive handling                                  |
|Standard library `crypto/sha256`                              |Checksum verification                             |

Keep dependencies minimal. Avoid large frameworks. The standard library handles most of the heavy lifting.

-----

## 10. Claude Code Prompt

Below is the prompt to give to Claude Code to generate the Go CLI.

-----

### PROMPT FOR CLAUDE CODE:

```
Read the attached context document (x40-ultra-valetudo-rooting-context.md) thoroughly before starting. It contains the complete rooting procedure, known gotchas, safety rules, and project structure for a Go CLI tool.

Build a Go CLI tool called `dreame-root` that automates and guides the Dreame X40 Ultra Valetudo rooting process. The tool runs on a Debian 13 Live (x86_64) environment and orchestrates `sunxi-fel` and `fastboot` commands with safety gates.

## Project setup

Initialize a Go module at `dreame-root/` with `go mod init dreame-root`. Use Go 1.22+. The project structure is defined in section 6 of the context document. Follow it exactly.

Dependencies: `github.com/spf13/cobra`, `github.com/schollz/progressbar/v3`, `github.com/fatih/color`. Everything else via standard library.

## What to build

### main.go
Cobra root command with `--workspace` flag (default `~/dreame-workspace`). Register subcommands: prep, recon, flash, install, snapshot, status. Global pre-run hook that initializes the logger (tee to terminal + workspace log file).

### internal/logger/logger.go
Logger that writes to both os.Stdout (with colors) and a timestamped log file in the workspace logs/ directory. Every log line gets an ISO 8601 timestamp. Log exec calls with full command, args, exit code, duration. Use slog or a simple custom implementation — don't pull in a heavy logging framework.

### internal/ui/printer.go
Colored terminal output functions: Info (cyan), Warn (yellow), Error (bold red), Success (green), Header (bold white), Banner (large ASCII-style header for phase starts). Also a Step function that prints "[n/total] Description..." for progress tracking within a phase.

### internal/ui/timer.go
A goroutine-based elapsed timer that prints to stderr showing "⏱ Elapsed: XXs / 160s" updating every second. Turns yellow at 120s, red at 150s. Startable/stoppable. Used during Phase 2 flash sequence.

### internal/ui/progress.go
Wrapper around schollz/progressbar for download progress display.

### internal/workspace/workspace.go
Manages workspace paths. Constructor takes base path, creates all subdirectories (stage1/, samples/, dustbuilder/, valetudo/, backups/, logs/). Methods to resolve paths within workspace. Idempotent — safe to call multiple times.

### internal/workspace/state.go
The state.json schema is defined in section 6 of the context doc. Implement Load (read + unmarshal, return zero state if file doesn't exist), Save (marshal + write atomically via temp file + rename), and accessor methods for each field. Phase completion is recorded with timestamp.

### internal/exec/runner.go
Core subprocess runner. Takes command name, args, optional working directory, optional context (for timeouts). Returns structured result: stdout, stderr, exit code, duration. Logs everything via the logger. Captures both stdout and stderr as strings. Does NOT use shell — direct exec only.

### internal/exec/fastboot.go
Fastboot-specific runner built on top of runner.go. Key function: `RunChecked(ctx, args...)` that runs a fastboot command and parses the combined output for "OKAY" or "FAILED". Returns a typed error on failure with the full output included. The error message must be clear about what failed and what the user should do (usually: stop, power off robot, re-read instructions). Also: `GetVar(ctx, varname)` that runs `fastboot getvar` and parses the value. And `GetStaged(ctx, outputPath)` for the data sampling commands. Note that fastboot prints most of its useful output to stderr, not stdout — the parser must check both.

### internal/exec/fel.go
sunxi-fel runner. `Verify(ctx)` runs `sunxi-fel ver` and checks for success. `Write(ctx, addr, filepath)` and `Exe(ctx, addr)` for push and execute. `BootToFastboot(ctx, fsblPath, payloadPath)` orchestrates the full FEL→fastboot sequence: write fsbl, exe fsbl, sleep 5 seconds, write payload, exe payload, then poll `fastboot devices` for up to 15 seconds waiting for the device to appear.

### internal/download/download.go
HTTP download with progress bar. Follows redirects (needed for GitHub releases). Verifies Content-Length if provided. Writes to temp file first, then renames on success. Optional expected-size check (min/max range). Also a function to download + extract tar.gz archives.

### internal/safety/checks.go
`RequireRoot()` — check uid 0, return error if not. `DetectVM()` — check /proc/cpuinfo for hypervisor flag, run systemd-detect-virt, return warning (not error) if VM detected. `CheckUSBControllers()` — verify /sys/bus/usb exists and has controllers.

### internal/safety/preflight.go
Interactive pre-flight checklist. Takes a list of check items (string descriptions). Displays them one by one, user must type 'y' for each. Any 'n' aborts with a message about which check failed. Used before Phase 2 flash.

### internal/safety/confirm.go
`ConfirmDangerous(prompt, requiredWord)` — displays the prompt in bold red, requires the user to type the exact word (e.g., "FLASH") to proceed. Any other input aborts. This is for Phase 2 point-of-no-return.

### cmd/prep.go
Implements `dreame-root prep`. Sequence:
1. RequireRoot(), DetectVM() (warn only), CheckUSBControllers()
2. Install packages via `apt-get install -y`: sunxi-tools, android-sdk-platform-tools, zip, unzip, wget, curl, openssh-client
3. Verify sunxi-fel and fastboot are available, log versions
4. Create workspace directories
5. Download stage1 FEL package from dustbuilder, extract tar.gz to stage1/
6. Download valetudo-helper-httpbridge from latest GitHub release to valetudo/
7. Download valetudo-aarch64 from latest GitHub release, rename to valetudo, put in valetudo/
8. Write udev rules for Allwinner FEL (1f3a:efe8) and Android fastboot (18d1:d00d) to /etc/udev/rules.d/99-dreame-root.rules, reload with udevadm
9. Generate workspace README.md
10. Save state with prep phase complete
11. Print summary and suggest `dreame-root snapshot` for Debian Live persistence

Handle already-completed steps gracefully (idempotent). If a file already exists with correct size, skip re-download.

### cmd/recon.go
Implements `dreame-root recon`. Sequence:
1. Load state, verify prep is complete
2. Print banner "PHASE 1: RECON"
3. Print FEL entry instructions (the physical button sequence), wait for Enter
4. Run fel.Verify() — if fails, offer retry loop
5. Run fel.BootToFastboot() using stage1/fsbl_ddr4.bin and stage1/payload.bin
6. Run fastboot.GetVar("dustversion"), display and save to state
7. Run fastboot.GetVar("config"), display prominently, save to state
8. Print large "SAVE THIS CONFIG VALUE" banner
9. Sample data: fastboot.GetStaged("samples/dustx100.bin"), verify size 380-420MB
10. fastboot oem stage1, then GetStaged("samples/dustx101.bin"), verify size
11. fastboot oem stage2, then GetStaged("samples/dustx102.bin"), verify size
12. Create zip of samples
13. Copy samples zip to backups/ as well
14. Print instructions: power off robot (hold power 15s), go to dustbuilder, enter config value, select FEL image, wait for email
15. Save state with recon phase complete

### cmd/flash.go
Implements `dreame-root flash <zip-path>`. This is the safety-critical one. Sequence:
1. Load state, verify recon is complete
2. Print banner "PHASE 2: FLASH (DANGER ZONE)"
3. Verify zip path exists, unpack to dustbuilder/
4. Verify all expected files present: check.txt, toc1.img, boot.img, rootfs.img, fsbl.bin, payload.bin
5. Read check.txt content, trim whitespace, save to state
6. Load config value from state, display both config and check values
7. Display FULL command preview showing exactly what will be executed
8. Run pre-flight checklist:
   - "Robot is docked in its base station"
   - "Robot is charging (LED indicates charging)"
   - "USB cable is connected from breakout PCB to this computer"
   - "OTG ID Jumper on breakout PCB is NOT set"
   - "You have read and understood the full flashing procedure"
9. Display point-of-no-return warning
10. ConfirmDangerous("Type FLASH to proceed with firmware flashing", "FLASH")
11. Print FEL entry instructions, wait for Enter
12. fel.Verify() — if fails, offer retry (this is before the dangerous part, safe to retry)
13. fel.BootToFastboot() using dustbuilder/fsbl.bin and dustbuilder/payload.bin
14. Start the elapsed timer goroutine (visible on stderr)
15. Execute flash sequence. Every command uses fastboot.RunChecked(). On ANY error, print BOLD RED abort message with instructions, stop timer, exit 1:
    - fastboot getvar config (informational, verify communication)
    - fastboot oem dust <check_value>
    - fastboot oem prep
    - fastboot flash toc1 toc1.img
    - fastboot flash boot1 boot.img
    - fastboot flash rootfs1 rootfs.img
    - fastboot flash boot2 boot.img
    - fastboot flash rootfs2 rootfs.img
16. Stop timer
17. fastboot reboot
18. Print SUCCESS banner
19. Save state with flash phase complete

### cmd/install.go
Implements `dreame-root install`. Sequence:
1. Load state, verify flash is complete
2. Print banner "PHASE 3: INSTALL VALETUDO"
3. Print instructions to connect laptop Wi-Fi to robot's AP
4. Copy valetudo binary to a temp httpbridge www/ directory
5. Start httpbridge subprocess in background, capture its output to find the listen address
6. Register cleanup (kill httpbridge) on exit via defer/signal handling
7. Wait for user to confirm Wi-Fi connection
8. Attempt TCP connection to 192.168.5.1:22 to verify connectivity
9. Print SSH command: `ssh root@192.168.5.1` (note: key from dustbuilder)
10. Print backup commands user should run on robot (tar + curl upload)
11. Wait for user confirmation that backup was uploaded
12. Verify backups/backup.tar exists and is non-zero (httpbridge saves uploads to www/uploads/)
13. Move backup.tar to workspace backups/
14. Print Valetudo install commands for user to run on robot (wget, mv, chmod, cp, reboot)
15. Wait for user to confirm Valetudo is installed
16. Print post-root checks:
    - Negative deviceId: explain what to check and how to fix
    - Wi-Fi connectivity: provide the fix one-liner
    - Suggest running post-root-diagnostic.sh on robot
17. Save state with install phase complete
18. Print final SUCCESS banner with next steps (getting-started URL)

### cmd/snapshot.go
Implements `dreame-root snapshot <destination>`. rsync the entire workspace to the destination path with --progress. Verify the copy by comparing file counts and total size.

### cmd/status.go
Implements `dreame-root status`. Pretty-print the state.json: completed phases with timestamps (green check / red X), config value (if known), tool versions, file inventory with sizes.

### scripts/post-root-diagnostic.sh
POSIX shell script (#!/bin/sh, not bash — robot uses busybox). Checks:
- /data/valetudo exists and is executable
- Valetudo process running (pgrep or ps | grep)
- Valetudo version (/data/valetudo --version or similar)
- /mnt/private/ULI/factory/did.txt content (negative = warn)
- Wi-Fi status (ip addr, wpa_supplicant running)
- Disk usage (df -h /data)
- Firmware info (cat /etc/os-release or equivalent dreame file)
Output: clean status report with OK/WARN/FAIL per check.

### Makefile
Targets:
- `build`: `go build -o dreame-root .`
- `build-linux`: `GOOS=linux GOARCH=amd64 go build -o dreame-root .`
- `test`: `go test ./...`
- `clean`: remove binary
- `lint`: `golangci-lint run` (if available)

## Code style requirements

- All errors must be handled explicitly. No `_` for errors anywhere in the codebase.
- Use `fmt.Errorf("context: %w", err)` for error wrapping consistently.
- Use `context.Context` propagation throughout — every exec call, every download, every long operation.
- Signal handling: catch SIGINT/SIGTERM, run cleanup (kill httpbridge if running, stop timer), exit gracefully.
- No global state. Pass dependencies (workspace, logger, state) explicitly.
- Keep functions short and focused. The cmd/ files should read like a narrative of the rooting process.
- Comments should explain WHY, not WHAT. The what should be obvious from the code.
- Use table-driven tests where applicable (especially for fastboot output parsing).
```

-----

*End of context document.*
