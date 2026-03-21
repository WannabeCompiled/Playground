# Phase 3: Install Valetudo

The robot is now running rooted firmware. This phase installs Valetudo and connects the robot to your home Wi-Fi.

---

## Step 1 — Connect to the Robot's Wi-Fi AP

After rebooting with rooted firmware, the robot creates its own Wi-Fi access point.

1. On your laptop, scan for Wi-Fi networks
2. Connect to the robot's AP (named something like `dreame-XXXX`)
3. If the AP doesn't appear, press the two outer buttons on the robot simultaneously

> **Android users:** Disable mobile data first, or Android will route traffic through cellular instead of the robot's network.

---

## Step 2 — Start the HTTP Bridge

The HTTP bridge lets you transfer files between your laptop and the robot. In a terminal on your laptop:

```bash
cd ~/dreame-workspace
mkdir -p www/uploads
cp valetudo www/valetudo
./valetudo-helper-httpbridge-amd64
```

Note the IP address it listens on. It should be in the `192.168.5.x` range (e.g., `192.168.5.101`). You'll need this IP for the commands below.

**Keep this terminal open** — the bridge must stay running.

---

## Step 3 — SSH Into the Robot

The SSH key comes from the dustbuilder zip. Open a **new terminal**:

```bash
ssh -i ~/dreame-workspace/dustbuilder/<keyfile> root@192.168.5.1
```

Replace `<keyfile>` with the actual key file name from the dustbuilder zip (check the zip contents if unsure).

You should now have a root shell on the robot.

---

## Step 4 — Backup Critical Data

**Do this BEFORE anything else.** This backup contains factory calibration data that cannot be recreated.

On the robot (via SSH):

```bash
tar cvf /tmp/backup.tar /mnt/private/ /mnt/misc/
```

Upload to your laptop via the HTTP bridge:

```bash
curl -X POST http://192.168.5.101:1337/upload -F 'file=@/tmp/backup.tar'
```

(Replace `192.168.5.101` with whatever IP the bridge reported in Step 2.)

**Verify** on your laptop (in another terminal) that the backup exists and has non-zero size:

```bash
ls -la ~/dreame-workspace/www/uploads/backup.tar
```

**Keep this file forever.** Copy it to a USB drive, another machine, cloud storage — anywhere persistent. If something goes catastrophically wrong later, this backup is your lifeline.

---

## Step 5 — Install Valetudo

On the robot via SSH (replace the IP if yours is different):

```bash
wget http://192.168.5.101:1337/valetudo
mv /tmp/valetudo /data/valetudo
chmod +x /data/valetudo
cp /misc/_root_postboot.sh.tpl /data/_root_postboot.sh
chmod +x /data/_root_postboot.sh
reboot
```

The robot will reboot. Valetudo will start automatically on boot.

---

## Step 6 — Connect Robot to Home Wi-Fi

After reboot:

1. Connect your laptop to the robot's Wi-Fi AP again
2. Open **http://192.168.5.1** in your browser
3. You should see the Valetudo web UI
4. Use the UI to configure your home Wi-Fi credentials
5. The robot will disconnect from the AP and join your home network

After the robot joins your home Wi-Fi, access Valetudo at the robot's new IP address on your home network.

---

**Next step:** [06-post-root-fixes.md](06-post-root-fixes.md)
