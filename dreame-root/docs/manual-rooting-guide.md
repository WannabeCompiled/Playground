# Dreame X40 Ultra — Manual Fastboot Rooting Guide

This is a **complete, standalone, step-by-step** guide for rooting the Dreame X40 Ultra via fastboot and installing Valetudo. Use this if the `dreame-root` automation tool fails at any point, or if you prefer to run the commands yourself.

Every command is listed exactly as you should type it. Nothing is omitted.

---

## Prerequisites

### Hardware

- Dreame X40 Ultra robot vacuum
- [Dreame Breakout PCB](https://github.com/Hypfer/valetudo-dreameadapter) plugged into the robot's debug connector
- Micro USB cable (must be a **data cable**, not charge-only — short cables are more reliable)
- x86_64 laptop/desktop running **natively** (NOT a VM — USB timing breaks in VMs)
- USB 2.0 port preferred (USB 3.0 ports have known timing issues with FEL/fastboot)

### Software

Boot into **Debian 13 Live (KDE)** from a USB stick. Then open a root shell:

```bash
sudo -i
```

Install required packages:

```bash
apt-get update
apt-get install -y sunxi-tools android-sdk-platform-tools zip unzip wget curl openssh-client
```

Verify tools are available:

```bash
sunxi-fel --version
fastboot --version
```

### Downloads (do this BEFORE touching the robot)

Create a working directory:

```bash
mkdir -p ~/dreame-workspace && cd ~/dreame-workspace
```

Download the Stage 1 FEL package:

```bash
wget https://builder.dontvacuum.me/nextgen/dust-fel-mr813.tar.gz
tar xzf dust-fel-mr813.tar.gz
```

You should now have: `payload.bin`, `fsbl_ddr4.bin`, `fsbl_ddr3.bin`

Download Valetudo (for later):

```bash
wget -O valetudo https://github.com/Hypfer/Valetudo/releases/latest/download/valetudo-aarch64
chmod +x valetudo
```

Download the HTTP bridge helper (for later):

```bash
wget https://github.com/Hypfer/valetudo-helper-httpbridge/releases/latest/download/valetudo-helper-httpbridge-amd64
chmod +x valetudo-helper-httpbridge-amd64
```

### USB permissions

```bash
cat > /etc/udev/rules.d/99-dreame-root.rules << 'UDEV'
SUBSYSTEM=="usb", ATTR{idVendor}=="1f3a", ATTR{idProduct}=="efe8", MODE="0666"
SUBSYSTEM=="usb", ATTR{idVendor}=="18d1", ATTR{idProduct}=="d00d", MODE="0666"
UDEV
udevadm control --reload-rules
udevadm trigger
```

---

## Phase 0: Factory Reset (if needed)

**Only needed if** the robot was ever connected to the Dreame/Xiaomi app or any cloud service.

Press and hold the **reset button** (next to the Wi-Fi LED) until the robot announces the reset. Wait for it to complete.

If you've only used physical buttons and never connected to any app, skip this.

---

## Phase 1: Recon (Gather Config Value & Data Samples)

### Step 1 — Enter FEL Mode

1. Plug breakout PCB into robot debug connector
2. **Verify** USB OTG ID Jumper on breakout PCB is **NOT** set
3. Plug Micro USB cable into breakout PCB (do **NOT** connect to laptop yet)
4. **Press and hold** the PCB button
5. **While still holding** the PCB button, **also press and hold** the robot power button
6. After **5 seconds**, **release** the robot power button (keep holding PCB button!)
7. Continue holding PCB button for **3 more seconds**, then release
8. Robot button LEDs should start pulsing
9. **Now** plug the USB cable into your laptop

### Step 2 — Verify FEL Connection

```bash
sunxi-fel ver
```

You should see SoC information containing "AWUSBFEX". If you get an error, unplug, power off the robot (hold power 15 seconds), and repeat Step 1.

### Step 3 — Push FSBL and Boot to Fastboot

The X40 Ultra uses **DDR4**. Use `fsbl_ddr4.bin` (NOT ddr3).

```bash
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

### Step 4 — Get Config Value

```bash
fastboot getvar config
```

Output looks like: `config: 836064ae31f4806c844f708ab8398367`

**WRITE THIS VALUE DOWN. You need it for dustbuilder and it's how you identify your device.**

Also grab the dust version:

```bash
fastboot getvar dustversion
```

### Step 5 — Sample Firmware Data (~1.2 GB total)

Each sample is ~400 MB. This supports disaster recovery.

```bash
fastboot get_staged dustx100.bin
du -h dustx100.bin
# Should be ~400 MB

fastboot oem stage1
fastboot get_staged dustx101.bin
du -h dustx101.bin
# Should be ~400 MB

fastboot oem stage2
fastboot get_staged dustx102.bin
du -h dustx102.bin
# Should be ~400 MB
```

> **Note:** The hardware watchdog may reboot the robot mid-sampling. This is harmless at this stage. Just re-enter FEL mode (Step 1) and continue where you left off.

Package the samples:

```bash
zip dreame_x40ultra_samples.zip dustx100.bin dustx101.bin dustx102.bin
du -h dreame_x40ultra_samples.zip
# Should be ~1.2 GB
```

### Step 6 — Power Off and Build Firmware

Power off the robot: **hold the power button for 15 seconds**. Unplug USB.

Now go to **https://builder.dontvacuum.me**:

1. Select robot model: **Dreame X40 Ultra**
2. Enter the **config value** from Step 4
3. Check **"Create FEL image (for initial rooting via USB)"**
4. Submit and wait for the email with a download link

If the config value is rejected, upload your `dreame_x40ultra_samples.zip` to **https://check.builder.dontvacuum.me/** and wait for developer support (may take days/weeks).

### Step 7 — Download and Unpack Firmware

Once you receive the email, download the zip file (named something like `dreame.vacuum.rXXXX_XXXX_fel_ng.zip`).

```bash
mkdir -p ~/dreame-workspace/dustbuilder
cd ~/dreame-workspace/dustbuilder
unzip /path/to/dreame.vacuum.rXXXX_XXXX_fel_ng.zip
```

Verify all required files are present:

```bash
ls -la check.txt toc1.img boot.img rootfs.img fsbl.bin payload.bin
```

Open `check.txt` and copy its contents:

```bash
cat check.txt
```

**Save this value — you'll need it in Phase 2.**

> **IMPORTANT:** The zip contains its OWN `fsbl.bin` and `payload.bin`. In Phase 2, use THESE files, NOT the ones from the Stage 1 package.

---

## Phase 2: Flash Rooted Firmware

### THIS IS THE DANGEROUS PART

Once you enter fastboot, a **160-second hardware watchdog timer** starts. You must complete ALL flash commands before it expires, or the robot reboots mid-flash, potentially **soft-bricking** the device.

**Prepare BEFORE starting:**

1. Open a text editor with the commands below, filled in with your actual check value
2. Make sure you can copy-paste quickly
3. Robot must be **docked and charging**
4. Battery should not be critically depleted

### Step 1 — Pre-stage Your Commands

Copy these commands into a text editor and replace `<CHECK_VALUE>` with the contents of `check.txt`:

```bash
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

### Step 2 — Enter FEL Mode Again

Same physical procedure as Phase 1, Step 1:

1. Plug breakout PCB into robot debug connector
2. USB OTG ID Jumper is **NOT** set
3. Plug Micro USB cable into breakout PCB (not laptop yet)
4. Press and hold PCB button
5. Also press and hold robot power button
6. After 5 seconds, release robot power button (keep holding PCB button)
7. Hold PCB button 3 more seconds, then release
8. LEDs pulse
9. Plug USB into laptop

### Step 3 — Boot to Fastboot Using ZIP's Files

**Use `fsbl.bin` and `payload.bin` FROM THE DUSTBUILDER ZIP**, not the Stage 1 ones:

```bash
cd ~/dreame-workspace/dustbuilder

sunxi-fel ver
# Verify you see AWUSBFEX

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

### Step 4 — Execute the Flash Sequence

**START A TIMER NOW.** You have ~160 seconds.

Run each command and verify it returns **OKAY**:

```bash
fastboot getvar config
```

Verify the config value matches what you got during recon.

```bash
fastboot oem dust <CHECK_VALUE>
```

**MUST return OKAY.** If it returns FAILED: **STOP. Power off the robot (hold power 15s). Do NOT continue.** The check value is wrong.

```bash
fastboot oem prep
```

**MUST return OKAY.** If it returns FAILED: **STOP. Power off the robot. Do NOT continue.**

```bash
fastboot flash toc1 toc1.img
```

**MUST return OKAY.** If it fails at this point, you can still safely power off.

> **AFTER toc1 succeeds, you are past the point of no return.** Secure boot has been defeated. The remaining partitions MUST be written. **DO NOT power off the robot until ALL commands below complete.**

```bash
fastboot flash boot1 boot.img
fastboot flash rootfs1 rootfs.img
fastboot flash boot2 boot.img
fastboot flash rootfs2 rootfs.img
```

> You may see `"Invalid sparse file format at header magic"` warnings. **This is normal and safe to ignore.** But every command MUST still return **OKAY**.

Finally:

```bash
fastboot reboot
```

If the robot boots normally (LEDs pulse), **rooting succeeded**.

### What To Do If Something Fails AFTER toc1

If `boot1`, `rootfs1`, `boot2`, or `rootfs2` flash fails after toc1 succeeded:

1. **DO NOT power off the robot**
2. **Stay in fastboot** and retry the failed command and all remaining ones
3. If fastboot has disconnected, re-enter FEL mode and boot back to fastboot, then run the remaining flash commands
4. Only power off once ALL boot/rootfs partitions have been successfully written

---

## Phase 3: Install Valetudo

### Step 1 — Connect to Robot's Wi-Fi

After the robot reboots with rooted firmware, it creates a Wi-Fi access point.

1. On your laptop, connect to the robot's Wi-Fi AP
2. If the AP doesn't appear, press the two outer buttons on the robot simultaneously

> On Android phones: disable mobile data first, or the OS will route traffic away from the robot's network.

### Step 2 — Start the HTTP Bridge

In a terminal on your laptop:

```bash
cd ~/dreame-workspace
mkdir -p www/uploads
cp valetudo www/valetudo
./valetudo-helper-httpbridge-amd64
```

Note the IP address it listens on (should be in the `192.168.5.x` range, e.g., `192.168.5.101`).

### Step 3 — SSH Into the Robot

The SSH key comes from the dustbuilder zip. In a new terminal:

```bash
ssh -i ~/dreame-workspace/dustbuilder/your_keyfile root@192.168.5.1
```

(Check the dustbuilder zip for the exact key file name.)

### Step 4 — Backup Critical Data (DO THIS FIRST)

On the robot via SSH:

```bash
tar cvf /tmp/backup.tar /mnt/private/ /mnt/misc/
```

Upload to your laptop via the HTTP bridge:

```bash
curl -X POST http://192.168.5.101:1337/upload -F 'file=@/tmp/backup.tar'
```

**Verify** on your laptop that `www/uploads/backup.tar` exists and has non-zero size:

```bash
ls -la ~/dreame-workspace/www/uploads/backup.tar
```

**Keep this backup file safe.** Copy it to a USB drive or another machine.

### Step 5 — Install Valetudo

On the robot via SSH (replace the IP if yours is different):

```bash
wget http://192.168.5.101:1337/valetudo
mv /tmp/valetudo /data/valetudo
chmod +x /data/valetudo
cp /misc/_root_postboot.sh.tpl /data/_root_postboot.sh
chmod +x /data/_root_postboot.sh
reboot
```

### Step 6 — Connect to Home Wi-Fi

After reboot:

1. Connect to the robot's Wi-Fi AP again
2. Open `http://192.168.5.1` in your browser
3. Use the Valetudo web UI to configure your home Wi-Fi credentials
4. The robot will disconnect from the AP and join your home network

---

## Post-Root: Known Issues & Fixes

### Wi-Fi Connectivity Problems

If the robot refuses to stay connected to your home Wi-Fi after rooting:

```bash
ssh root@<robot-ip>
rm -f /data/config/miio/wifi.conf /data/config/wifi/wpa_supplicant.conf /var/run/wpa_supplicant.conf
dreame_release.na -c 9 -i ap_info -m " "
reboot
```

Then reconfigure Wi-Fi via the Valetudo web UI.

### Negative deviceId (Robots Manufactured ~Aug 2025+)

Since this is a recent purchase (March 2026), the robot very likely has a negative deviceId, which breaks miio auto-detection.

Check on the robot:

```bash
cat /mnt/private/ULI/factory/did.txt
```

If the value is negative, fix it:

```bash
mount -o remount,rw /mnt/private
cp /mnt/private/ULI/factory/did.txt /mnt/private/ULI/factory/did_orig.txt
sync
```

Edit the file to make the value positive (remove the minus sign):

```bash
nano /mnt/private/ULI/factory/did.txt
```

Then:

```bash
rm /data/config/miio/device.conf
reboot
```

---

## Important Reminders

- **Debian Live = everything is in RAM.** Save your workspace to a USB drive before shutting down: `cp -r ~/dreame-workspace /mnt/<usb-drive>/`
- **Keep your config value forever.** You'll need it for future firmware updates.
- **Keep your backup.tar forever.** It contains factory calibration data that cannot be recreated.
- **Keep your samples zip.** Dustbuilder developers may need it for future support.
- After Valetudo is running, proceed with the [Valetudo Getting Started Guide](https://valetudo.cloud/pages/general/getting-started.html).
