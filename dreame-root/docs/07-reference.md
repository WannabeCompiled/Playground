# Reference

---

## What To Keep Forever

| Item | Why |
|------|-----|
| **Config value** | Required for all future firmware updates via dustbuilder |
| **backup.tar** | Contains factory calibration data (sensor calibration, device identity) that cannot be recreated |
| **Samples zip** | Dustbuilder developers may need it for future support or new firmware versions |
| **Dustbuilder zip** | In case you need to re-flash (keeps the correct check.txt and firmware images) |

---

## Debian Live Reminder

If running from Debian Live USB, your filesystem is entirely in RAM. **Save before shutting down:**

```bash
cp -r ~/dreame-workspace /mnt/<usb-drive>/
```

Or use:

```bash
dreame-root snapshot /mnt/<usb-drive>/
```

---

## Useful URLs

| Resource | URL |
|----------|-----|
| Valetudo Getting Started | https://valetudo.cloud/pages/general/getting-started.html |
| Valetudo Supported Robots | https://valetudo.cloud/pages/general/supported-robots.html |
| Dreame Fastboot Rooting Guide | https://valetudo.cloud/pages/installation/dreame.html#fastboot |
| Dustbuilder | https://builder.dontvacuum.me |
| Config Check Upload | https://check.builder.dontvacuum.me/ |
| Valetudo Releases | https://github.com/Hypfer/Valetudo/releases/latest |
| HTTP Bridge | https://github.com/Hypfer/valetudo-helper-httpbridge |
| Breakout PCB | https://github.com/Hypfer/valetudo-dreameadapter |

---

## Quick Command Reference

### Enter FEL mode (physical steps)

1. Plug breakout PCB → 2. OTG jumper NOT set → 3. USB cable in PCB (not laptop) → 4. Hold PCB button → 5. Also hold power button → 6. Release power after 5s → 7. Release PCB after 3 more s → 8. LEDs pulse → 9. Plug USB into laptop

### Boot to fastboot (from FEL)

```bash
sunxi-fel write 0x28000 fsbl.bin
sunxi-fel exe 0x28000
sleep 5
sunxi-fel write 0x4a000000 payload.bin
sunxi-fel exe 0x4a000000
```

### Full flash sequence

```bash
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
