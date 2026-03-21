# Phase 2: Flash Rooted Firmware

## THIS IS THE DANGEROUS PART

Once you enter fastboot, a **160-second hardware watchdog timer** starts. You must complete ALL flash commands before it expires, or the robot reboots mid-flash, potentially **soft-bricking** the device.

**Read this entire document before starting. Do not read it for the first time while the timer is running.**

---

## Before You Begin — Checklist

Confirm ALL of these before proceeding:

- [ ] Robot is **docked** in its base station
- [ ] Robot is **charging** (LED indicates charging) and battery is not critically low
- [ ] USB cable is a **known-good data cable** (short, not charge-only), plugged into a **USB 2.0 port**
- [ ] No other Android/fastboot devices are connected to this computer
- [ ] USB OTG ID Jumper on breakout PCB is **NOT** set
- [ ] You have the **check.txt** value from the dustbuilder zip ready to paste
- [ ] You have read and understood everything below

---

## Step 1 — Pre-stage Your Commands

Copy these commands into a text editor. Replace `<CHECK_VALUE>` with the contents of `check.txt` from the dustbuilder zip.

```
cd ~/dreame-workspace/dustbuilder

fastboot getvar config
fastboot oem dust <CHECK_VALUE>
fastboot oem prep
fastboot flash toc1 toc1.img
fastboot flash boot1 boot.img
fastboot flash rootfs1 rootfs.img
fastboot flash boot2 boot.img
fastboot flash rootfs2 rootfs.img
fastboot reboot
```

Have these ready to copy-paste one by one. Speed matters.

---

## Step 2 — Enter FEL Mode

Same physical procedure as during recon:

1. Plug breakout PCB into robot debug connector
2. USB OTG ID Jumper is **NOT** set
3. Plug Micro USB cable into breakout PCB (not laptop yet)
4. Press and hold PCB button
5. Also press and hold robot power button
6. After 5 seconds, release robot power button (keep holding PCB button)
7. Hold PCB button 3 more seconds, then release
8. LEDs pulse
9. Plug USB into laptop (USB 2.0 port)

---

## Step 3 — Boot to Fastboot

**Use the files FROM THE DUSTBUILDER ZIP** (not the Stage 1 ones):

```bash
cd ~/dreame-workspace/dustbuilder

sunxi-fel ver
```

Verify you see `AWUSBFEX`. If not, unplug, power off (hold 15s), and redo Step 2.

```bash
sunxi-fel write 0x28000 fsbl.bin
sunxi-fel exe 0x28000
sleep 5

sunxi-fel write 0x4a000000 payload.bin
sunxi-fel exe 0x4a000000
```

Wait a few seconds, then verify:

```bash
fastboot devices
```

You should see exactly one device listed.

---

## Step 4 — Execute the Flash Sequence

**START A TIMER NOW.** You have approximately 160 seconds total.

### 4a — Verify device identity

```bash
fastboot getvar config
```

Verify the output matches the config value you captured during recon. If it doesn't match, **STOP — wrong device or corrupted state**.

### 4b — Authenticate with dust

```bash
fastboot oem dust <CHECK_VALUE>
```

**MUST return `OKAY`.**

If it returns `FAILED`:
- **STOP. Do NOT continue.**
- Power off the robot (hold power 15s).
- The check value is wrong or doesn't match your device.

### 4c — Prepare for flash

```bash
fastboot oem prep
```

**MUST return `OKAY`.**

If it returns `FAILED`:
- **STOP. Do NOT continue.**
- Power off the robot (hold power 15s).

### 4d — Flash toc1 (defeats secure boot)

```bash
fastboot flash toc1 toc1.img
```

**MUST return `OKAY`.**

If it fails at this point, you can still safely power off the robot.

---

### *** POINT OF NO RETURN ***

**After toc1 succeeds, secure boot has been defeated.** The remaining partitions MUST be written, or the device cannot boot.

**DO NOT power off the robot until ALL commands below complete successfully.**

---

### 4e — Flash boot and rootfs partitions

```bash
fastboot flash boot1 boot.img
```

```bash
fastboot flash rootfs1 rootfs.img
```

```bash
fastboot flash boot2 boot.img
```

```bash
fastboot flash rootfs2 rootfs.img
```

> You may see `"Invalid sparse file format at header magic"` warnings. **This is normal and safe to ignore.** But every command MUST still return `OKAY`.

### 4f — Reboot

```bash
fastboot reboot
```

If the robot boots normally (LEDs pulse), **rooting succeeded.**

---

## Recovery: What To Do If Something Fails AFTER toc1

If `boot1`, `rootfs1`, `boot2`, or `rootfs2` fails after toc1 succeeded:

### 1. DO NOT power off the robot

Powering off now means the device cannot boot (secure boot defeated but no valid boot/rootfs). This is a soft-brick.

### 2. Stay in fastboot and retry

Re-run the failed command and all remaining commands:

```bash
# Example: if boot1 failed, run boot1 and everything after it:
fastboot flash boot1 boot.img
fastboot flash rootfs1 rootfs.img
fastboot flash boot2 boot.img
fastboot flash rootfs2 rootfs.img
fastboot reboot
```

### 3. If fastboot has disconnected

If the USB connection was lost:

1. Re-enter FEL mode (Step 2 above)
2. Boot back to fastboot (Step 3 above)
3. Run the remaining flash commands (the ones that haven't succeeded yet)
4. Then `fastboot reboot`

### 4. Only power off once ALL partitions are written

Once `boot1`, `rootfs1`, `boot2`, `rootfs2` have ALL returned `OKAY`, it is safe to reboot or power off.

---

**Next step:** [05-install-valetudo.md](05-install-valetudo.md)
