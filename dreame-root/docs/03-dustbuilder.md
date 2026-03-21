# Dustbuilder: Request Rooted Firmware

This step happens on the web, not on the robot. You need the **config value** from Phase 1 (Recon).

---

## Step 1 — Submit Build Request

Go to **https://builder.dontvacuum.me**

1. Select robot model: **Dreame X40 Ultra**
2. Enter the **config value** you captured during recon
3. Check the box: **"Create FEL image (for initial rooting via USB)"**
4. Enter your email address
5. Submit

---

## Step 2 — Wait for Email

Dustbuilder will send you an email with a download link. This usually takes a few minutes, but can take longer during busy periods.

---

## Step 3 — If Config Value Is Rejected

If dustbuilder says "invalid config value":

1. Go to **https://check.builder.dontvacuum.me/**
2. Upload your `dreame_x40ultra_samples.zip` (the ~1.2 GB file from recon)
3. Wait for the developer to add support for your hardware variant

This can take **days or weeks** — the developers do this in their free time.

---

## Step 4 — Download and Unpack Firmware

Once you receive the email, download the zip file. It's named something like `dreame.vacuum.rXXXX_XXXX_fel_ng.zip`.

```bash
mkdir -p ~/dreame-workspace/dustbuilder
cd ~/dreame-workspace/dustbuilder
unzip /path/to/dreame.vacuum.rXXXX_XXXX_fel_ng.zip
```

Verify all required files are present:

```bash
ls -la check.txt toc1.img boot.img rootfs.img fsbl.bin payload.bin
```

All six files must exist. If any are missing, the zip is incomplete or corrupt — re-download it.

---

## Step 5 — Note the Check Value

```bash
cat check.txt
```

**Copy this value.** You'll paste it into a fastboot command during the flash phase.

---

## IMPORTANT

The dustbuilder zip contains its **own** `fsbl.bin` and `payload.bin`. These are **different** from the Stage 1 files you used during recon.

In the flash phase (next step), you **MUST** use the files from **this zip**, NOT the Stage 1 ones.

---

**Next step:** [04-flash.md](04-flash.md) — **Read it completely before starting.**
