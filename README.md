# LinuxWithSkates

A minimal x86_64 Linux system built to explore kernel modularity and userspace bootstrapping. It features a custom-configured 1.5MB kernel and a C-based init process that boots to a shell in under 500ms.

This project focuses on identifying the minimum viable components required to boot a Linux system, handle POSIX system calls, and provide an interactive userspace.

---

## Technical Specifications

* **Kernel:** Linux 6.12 (Mainline)
* **Image Size:** 1.5 MB (XZ compressed)
* **Boot Time:** 0.46s (Kernel load to shell prompt)
* **Userspace:** BusyBox 1.36.1 (Static build)
* **Memory Footprint:** < 16 MB

---

## Boot Architecture

The system bypasses standard init daemons (systemd/SysVinit) in favor of a direct kernel-to-userspace handoff.

1. **Loader:** QEMU/BIOS loads the compressed kernel image (`bzImage`).
2. **Kernel Init:** Kernel initializes CPU, memory, and PCI bus, then mounts the Initramfs from RAM.
3. **PID 1:** The kernel executes `/init` (compiled C binary).
4. **Userspace Setup:** `/init` mounts `/proc` and `/sys` virtual filesystems, measures boot duration via `CLOCK_BOOTTIME`, and executes `/bin/sh`.

---

## Configuration Strategy

### Kernel (`linux-6.12.67`)

Standard stripping strategies (`make defconfig`) resulted in a ~10MB image. This project uses an additive configuration approach via `make allnoconfig` (disabling all features) and enabling only the following dependencies:

* **64-bit Support:** `CONFIG_64BIT`
* **Binary Support:** `CONFIG_BINFMT_ELF`, `CONFIG_BINFMT_SCRIPT`
* **Virtual Filesystems:** `CONFIG_PROC_FS`, `CONFIG_SYSFS`, `CONFIG_DEVTMPFS`
* **Input/Output:** `CONFIG_TTY`, `CONFIG_SERIAL_8250` (Standard Serial Console)
* **Ramdisk:** `CONFIG_BLK_DEV_INITRD`

### Userspace (`busybox-1.36.1`)

Compiled statically to remove dependency on `glibc` or dynamic linkers (`ld-linux`). Provides core utilities (`ls`, `cat`, `mount`, `sh`) required for system interaction.

---

## Directory Structure

```text
.
├── configs/
│   ├── kernel.config      # Configuration for Linux 6.12 (1.5MB target)
│   └── busybox.config     # Static configuration for BusyBox
├── src/
│   └── init.c             # Custom PID 1 process
├── rootfs/                # Userspace filesystem root
├── Makefile               # Build system for automation
└── README.md

```

---

## Usage

### Requirements

* Linux host (x86_64)
* Build tools: `gcc`, `make`, `cpio`, `bison`, `flex`, `bc`
* Emulator: `qemu-system-x86_64`

### Build & Run

1. **Clone the repository:**
```bash
git clone https://github.com/yourusername/jetlang-os.git
cd jetlang-os

```


2. **Compile and Package:**
Builds the custom init binary and packs the `rootfs` into a `.cpio.gz` archive.
```bash
make

```


3. **Boot:**
Launches QEMU with the custom kernel and initramfs.
```bash
make run

```


*Exit QEMU with `Ctrl+A` then `x`.*

---

## License

* **Linux Kernel:** GPLv2
* **BusyBox:** GPLv2
* **Custom Code:** MIT
