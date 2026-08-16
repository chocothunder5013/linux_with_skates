# Build System, Kernel Configuration, and Deployment Guide

## 1. Prerequisites and Toolchain Requirements

To build and run LinuxWithSkates from source, the host system must be running Linux (x86_64) with the following tools installed:

| Tool / Dependency | Recommended Version | Purpose |
| --- | --- | --- |
| **GNU Make** | 4.3+ | Build system automation. |
| **GCC / Build Essential** | 12.0+ | Compiling kernel, BusyBox, and test binaries. |
| **Go Compiler** | 1.26.5+ | Compiling the PID 1 `/init` binary and orchestrator. |
| **QEMU System Emulator** | `qemu-system-x86_64` (7.0+) | Hardware-assisted microVM hypervisor execution. |
| **cpio & gzip** | Standard Linux utility | Archiving and compressing `initramfs`. |
| **e2fsprogs (`mkfs.ext4`)** | 1.46+ | Creating Ext4 formatted filesystem images. |
| **Linux Kernel Source** | `linux-6.12.67` | Extracted source directory in project root. |
| **BusyBox Source** | `busybox-1.36.1` | Extracted source directory in project root. |

---

## 2. Build Pipeline Architecture

The following diagram illustrates the workflow of the `Makefile` build pipeline:

```mermaid
flowchart TD
    subgraph Host_Build_System ["Host Build System"]
        SrcInit["src/init.go"] -->|"CGO_ENABLED=0 go build"| InitBin["init binary"]
        BusyBoxConfig["configs/busybox.config"] -->|"Copy to busybox-1.36.1/.config"| BusyBoxSrc["BusyBox Source Tree"]
        BusyBoxSrc -->|"make and make install"| RootFS["rootfs/ directory tree"]
        
        InitBin -->|"cpio -o -H newc | gzip"| InitRamFs["initramfs.cpio.gz"]
        RootFS -->|"dd and mkfs.ext4 -d rootfs"| BaseImg["base.img 64MB Ext4"]
    end

    subgraph Runtime_Orchestrator ["Runtime Orchestrator"]
        InitRamFs --> Orchestrator["orchestrator/main.go"]
        BaseImg --> Orchestrator
        KernelImg["linux-6.12.67/arch/x86/boot/bzImage"] --> Orchestrator
        Orchestrator -->|"go run main.go"| QEMUPool["QEMU MicroVM Warm Pools"]
    end
```

---

## 3. Step-by-Step Compilation Guide

### Step 1: Clean Stale Build Artifacts
```bash
make clean
```

### Step 2: Build Static BusyBox Userspace (`make build-busybox`)
Copies `configs/busybox.config` to the BusyBox source directory, compiles BusyBox statically with parallel build jobs (`nproc`), and stages the installed binary hierarchy in `rootfs/`.

```bash
make build-busybox
```

### Step 3: Build Static Go Init System (`make build-init`)
Compiles `src/init.go` as a static x86_64 Linux binary without CGO dependencies:
```bash
make build-init
```

### Step 4: Package Filesystem Artifacts (`make pack`)
1. Generates a 64MB zero-filled block file (`base.img`).
2. Formats `base.img` as Ext4 and populates it with `rootfs/` contents.
3. Packages the static `init` binary into a standalone `initramfs.cpio.gz` archive.

```bash
make pack
```

### Step 5: Full Build Shortcut
To run the entire pipeline sequentially:
```bash
make all
```

---

## 4. Makefile Reference Table

| Target | Dependencies | Action / Commands | Output Artifacts |
| --- | --- | --- | --- |
| `all` | `build-busybox`, `build-init`, `pack` | Executes the complete build workflow. | `init`, `base.img`, `initramfs.cpio.gz` |
| `build-busybox` | None | Statically compiles BusyBox and stages files into `rootfs/`. | `rootfs/bin/busybox`, `rootfs/` binaries |
| `build-init` | `src/init.go` | Compiles Go init binary for `GOOS=linux GOARCH=amd64`. | `init` |
| `pack` | `build-busybox`, `build-init` | Creates Ext4 `base.img` and packages `initramfs.cpio.gz`. | `base.img`, `initramfs.cpio.gz` |
| `clean` | None | Removes generated images, initramfs archives, and staged rootfs. | Cleans workspace |

---

## 5. Deployment & Production Setup

### 5.1 Systemd Service Unit (`/etc/systemd/system/linuxwithskates.service`)

To run the LinuxWithSkates Orchestrator as a persistent background system service:

```ini
[Unit]
Description=LinuxWithSkates MicroVM Orchestrator Service
After=network.target

[Service]
Type=simple
User=root
WorkingDirectory=/home/ishangupta/linux_with_skates/orchestrator
ExecStart=/usr/local/go/bin/go run main.go
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
```

### 5.2 Enabling and Starting the Service
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now linuxwithskates
sudo systemctl status linuxwithskates
```

---

## 6. Kernel and BusyBox Configuration Notes

* **Kernel Configuration (`configs/kernel.config`)**:
  - Configured for lightweight x86_64 microVM boot.
  - VirtIO drivers built in (`CONFIG_VIRTIO_BLK=y`, `CONFIG_VIRTIO_NET=y`, `CONFIG_VIRTIO_PCI=y`).
  - OverlayFS support enabled (`CONFIG_OVERLAY_FS=y`).
  - Ext4 support built in (`CONFIG_EXT4_FS=y`).
  - Unnecessary drivers, USB subsystems, and legacy graphics drivers stripped out for sub-second boot performance.

* **BusyBox Configuration (`configs/busybox.config`)**:
  - Configured for static binary linkage (`CONFIG_STATIC=y`).
  - Includes core utilities (`sh`, `ifconfig`, `route`, `chroot`, `cat`, `ls`, `mkdir`, `mount`, `umount`).
