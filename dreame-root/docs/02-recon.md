# Phase 1: Recon

Capture the config value and firmware samples from the robot. This data is needed to build rooted firmware.

Nothing in this phase can brick the robot. The hardware watchdog may reboot the robot mid-sampling — that's harmless. Just re-enter FEL mode and continue.

---

## Step 1 — Enter FEL Mode

This is a physical procedure on the robot and breakout PCB. The timing matters.

1. Plug breakout PCB into robot debug connector
2. **Verify** USB OTG ID Jumper on breakout PCB is **NOT** set
3. Plug Micro USB cable into breakout PCB (do **NOT** connect to laptop yet)
4. **Press and hold** the PCB button
5. **While still holding** the PCB button, **also press and hold** the robot power button
6. After **5 seconds**, **release** the robot power button (keep holding PCB button!)
7. Continue holding PCB button for **3 more seconds**, then release
8. Robot button LEDs should start pulsing
9. **Now** plug the USB cable into your laptop (use a USB 2.0 port)

---

## Step 2 — Verify FEL Connection

```bash
sunxi-fel ver
```

You should see SoC information containing `AWUSBFEX`.

If you get an error:
1. Unplug USB
2. Power off the robot (hold power 15 seconds)
3. Repeat Step 1

---

## Step 3 — Push FSBL and Boot to Fastboot

The X40 Ultra uses **DDR4**. Use `fsbl_ddr4.bin` (NOT ddr3).

```bash
cd ~/dreame-workspace
sunxi-fel write 0x28000 fsbl_ddr4.bin
sunxi-fel exe 0x28000
sleep 5
sunxi-fel write 0x4a000000 payload.bin
sunxi-fel exe 0x4a000000
```

Wait a few seconds, then verify fastboot:

```bash
fastboot devices
```

You should see a device listed. If not, wait a few more seconds and try again.

---

## Step 4 — Get Config Value

```bash
fastboot getvar config
```

Output looks like: `config: 836064ae31f4806c844f708ab8398367`

**WRITE THIS VALUE DOWN NOW.** You need it for dustbuilder and it's how your specific device is identified. Losing it means you can't build firmware for your robot.

Also grab the dust version:

```bash
fastboot getvar dustversion
```

---

## Step 5 — Sample Firmware Data

Three samples, ~400 MB each, ~1.2 GB total. This data supports disaster recovery and helps developers understand your hardware variant.

```bash
fastboot get_staged dustx100.bin
du -h dustx100.bin
```

Verify size is ~400 MB.

```bash
fastboot oem stage1
fastboot get_staged dustx101.bin
du -h dustx101.bin
```

Verify size is ~400 MB.

```bash
fastboot oem stage2
fastboot get_staged dustx102.bin
du -h dustx102.bin
```

Verify size is ~400 MB.

> **Note:** The hardware watchdog may reboot the robot mid-sampling. This is harmless at this stage. Just re-enter FEL mode (Step 1 above) and continue from the sample that was interrupted.

Package the samples:

```bash
zip dreame_x40ultra_samples.zip dustx100.bin dustx101.bin dustx102.bin
du -h dreame_x40ultra_samples.zip
```

Should be ~1.2 GB.

---

## Step 6 — Power Off

Power off the robot: **hold the power button for 15 seconds**. Unplug USB cable.

---

**Next step:** [03-dustbuilder.md](03-dustbuilder.md)
