# Post-Root: Known Issues & Fixes

These are documented issues that commonly affect the Dreame X40 Ultra after rooting. Check for both.

---

## Wi-Fi Connectivity Problems

**Symptom:** The robot refuses to stay connected to your home Wi-Fi, keeps disconnecting, or won't connect at all after setting credentials through Valetudo.

**Fix:**

SSH into the robot:

```bash
ssh root@<robot-ip>
```

Delete stale Wi-Fi config and reset the AP info:

```bash
rm -f /data/config/miio/wifi.conf
rm -f /data/config/wifi/wpa_supplicant.conf
rm -f /var/run/wpa_supplicant.conf
dreame_release.na -c 9 -i ap_info -m " "
reboot
```

After reboot, reconnect to the robot's Wi-Fi AP and reconfigure your home Wi-Fi through the Valetudo web UI (http://192.168.5.1).

---

## Negative deviceId

**Affects:** Robots manufactured approximately August 2025 and later. Since this is March 2026, your X40 Ultra very likely has this issue.

**Symptom:** Valetudo works but miio auto-detection is broken, preventing some integrations from finding the robot.

**Check:**

```bash
ssh root@<robot-ip>
cat /mnt/private/ULI/factory/did.txt
```

If the value is **negative** (starts with `-`), proceed with the fix below. If it's positive, you don't have this issue.

**Fix:**

```bash
# Remount as writable
mount -o remount,rw /mnt/private

# Backup the original file
cp /mnt/private/ULI/factory/did.txt /mnt/private/ULI/factory/did_orig.txt
sync
```

Edit the file to make the value positive (remove the minus sign):

```bash
nano /mnt/private/ULI/factory/did.txt
```

Save the file, then:

```bash
rm /data/config/miio/device.conf
reboot
```

---

**Next step:** [07-reference.md](07-reference.md)
