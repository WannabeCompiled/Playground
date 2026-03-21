# Dreame X40 Ultra — Manual Rooting Guide

This is a **complete, standalone** guide for rooting the Dreame X40 Ultra via fastboot and installing Valetudo. Use this if the `dreame-root` automation tool fails, or if you prefer to run the commands yourself.

Every command is listed exactly as you should type it. Nothing is omitted.

## Guide Structure

Follow the documents in order:

| Step | Document | What It Covers |
|------|----------|----------------|
| 1 | [00-prerequisites.md](00-prerequisites.md) | Hardware, software, downloads, USB setup |
| 2 | [01-factory-reset.md](01-factory-reset.md) | Factory reset (only if robot was cloud-connected) |
| 3 | [02-recon.md](02-recon.md) | FEL mode, config value capture, firmware sampling |
| 4 | [03-dustbuilder.md](03-dustbuilder.md) | Requesting rooted firmware from dustbuilder |
| 5 | [04-flash.md](04-flash.md) | **THE DANGEROUS PART** — flashing rooted firmware |
| 6 | [05-install-valetudo.md](05-install-valetudo.md) | Backup, Valetudo installation, Wi-Fi setup |
| 7 | [06-post-root-fixes.md](06-post-root-fixes.md) | Wi-Fi fix, negative deviceId fix |
| 8 | [07-reference.md](07-reference.md) | Important reminders, URLs, what to keep forever |

## Before You Start

Read **all** documents first, start to finish, before touching the robot. Phase 4 (flash) has a 160-second hardware timer — you cannot afford to be reading instructions for the first time while the clock is ticking.
