# Prerequisites

Everything you need to set up **before** touching the robot.

---

## Hardware

- **Dreame X40 Ultra** robot vacuum
- [Dreame Breakout PCB](https://github.com/Hypfer/valetudo-dreameadapter) plugged into the robot's debug connector
- **Micro USB data cable** — must be a data cable, not charge-only. Short cables are more reliable.
- **x86_64 laptop/desktop** running natively — **NOT a VM** (USB timing breaks in VMs)
- **USB 2.0 port** preferred — USB 3.0 ports have known timing issues with FEL/fastboot

---

## Software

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

---

## Downloads

Do this **before** touching the robot. Create a working directory first:

```bash
mkdir -p ~/dreame-workspace && cd ~/dreame-workspace
```

### Stage 1 FEL package

```bash
wget https://builder.dontvacuum.me/nextgen/dust-fel-mr813.tar.gz
tar xzf dust-fel-mr813.tar.gz
```

You should now have: `payload.bin`, `fsbl_ddr4.bin`, `fsbl_ddr3.bin`

### Valetudo binary (for Phase 5)

```bash
wget -O valetudo https://github.com/Hypfer/Valetudo/releases/latest/download/valetudo-aarch64
chmod +x valetudo
```

### HTTP bridge helper (for Phase 5)

```bash
wget https://github.com/Hypfer/valetudo-helper-httpbridge/releases/latest/download/valetudo-helper-httpbridge-amd64
chmod +x valetudo-helper-httpbridge-amd64
```

---

## USB Permissions

Set up udev rules so fastboot and FEL work without issues:

```bash
cat > /etc/udev/rules.d/99-dreame-root.rules << 'UDEV'
SUBSYSTEM=="usb", ATTR{idVendor}=="1f3a", ATTR{idProduct}=="efe8", MODE="0666"
SUBSYSTEM=="usb", ATTR{idVendor}=="18d1", ATTR{idProduct}=="d00d", MODE="0666"
UDEV
udevadm control --reload-rules
udevadm trigger
```

---

## Debian Live Warning

If you're running from Debian Live USB, your entire filesystem is in **RAM**. Everything in `~/dreame-workspace` will be **lost on reboot/shutdown**.

Before shutting down, always copy your workspace to a persistent drive:

```bash
cp -r ~/dreame-workspace /mnt/<usb-drive>/
```

---

**Next step:** [01-factory-reset.md](01-factory-reset.md)
