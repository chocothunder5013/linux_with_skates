# PID 1 Init Engine and Container Runtime Specification

## 1. Overview

The custom init engine (`src/init.go`) serves as the primary system initialization binary (PID 1) within the microVM. Compiled as a static, CGO-disabled Go binary, it is packed directly into `initramfs.cpio.gz` and executed by the Linux kernel immediately upon boot completion.

It performs virtual filesystem mounting, block device attachment, OverlayFS container setup, chroot jail configuration, networking initialization, and payload execution.

---

## 2. Initialization Pipeline Flowchart

The operational control flow executed by `src/init.go` during microVM boot is structured as follows:

```mermaid
flowchart TD
    Start(["Kernel Boot: Execute /init"]) --> MountVirtualFS["Mount /proc, /sys, /dev"]
    MountVirtualFS --> PollBlockDev{"Poll /dev/vda up to 2 seconds"}

    PollBlockDev -- Device Ready --> MountBaseOS["Mount /dev/vda Ext4 at /mnt/lower RDONLY"]
    PollBlockDev -- Timeout Exceeded --> FailExit["Boot Error"]

    MountBaseOS --> MountScratch["Mount tmpfs RAM disk at /mnt/scratch"]
    MountScratch --> CreateDirs["Create upper, work, merged directories"]

    CreateDirs --> MountOverlay["Mount OverlayFS on /mnt/scratch/merged"]
    MountOverlay --> BindPseudoFS["Bind-mount /proc, /sys, /dev into merged root"]

    BindPseudoFS --> SetupNet["Configure loopback, eth0, route, resolv.conf"]
    SetupNet --> EmitHandshake["Emit serial readiness token: VM_READY"]

    EmitHandshake --> CommandLoop{"Scan Stdin line-by-line"}
    CommandLoop -- Valid Command --> ExecChroot["Execute via BusyBox chroot /bin/sh -c"]
    ExecChroot --> CommandLoop
    CommandLoop -- Empty Line --> CommandLoop
    CommandLoop -- Exit Command --> TriggerReboot["Invoke syscall.Reboot LINUX_REBOOT_CMD_RESTART"]
    TriggerReboot --> End(["MicroVM Process Exit"])
```

---

## 3. Detailed Component Breakdown

### 3.1 Kernel Pseudo-Filesystem Initialization
Upon startup, the init engine creates required mount directories and issues system calls to attach standard kernel virtual filesystems:
* `proc` mounted at `/proc`
* `sysfs` mounted at `/sys`
* `devtmpfs` mounted at `/dev`

### 3.2 Block Device Polling (`/dev/vda`)
Because VirtIO block devices are initialized asynchronously by the Linux kernel PCI subsystem, `/init` enters a polling loop (up to 20 iterations with 100ms sleep intervals, total 2.0s timeout) waiting for device node `/dev/vda` to appear before proceeding.

### 3.3 OverlayFS Construction
To guarantee complete isolation and ephemeral immutability, `/init` constructs an OverlayFS mount tree:
1. Mounts `/dev/vda` as a read-only Ext4 filesystem at `/mnt/lower`.
2. Mounts an in-memory `tmpfs` RAM disk at `/mnt/scratch`.
3. Creates subdirectories `/mnt/scratch/upper`, `/mnt/scratch/work`, and `/mnt/scratch/merged`.
4. Executes the `overlay` mount call:
   ```go
   overlayOpts := "lowerdir=/mnt/lower,upperdir=/mnt/scratch/upper,workdir=/mnt/scratch/work"
   syscall.Mount("overlay", "/mnt/scratch/merged", "overlay", 0, overlayOpts)
   ```
5. Bind-mounts `/proc`, `/sys`, and `/dev` into `/mnt/scratch/merged/{proc,sys,dev}` so chrooted user processes retain full system visibility.

### 3.4 Container Networking Configuration
Networking is configured inside the container environment using helper function `runChroot`:
* `ifconfig lo 127.0.0.1 up`
* `ifconfig eth0 10.0.2.15 netmask 255.255.255.0 up` (Ignored in Enclave mode)
* `route add default gw 10.0.2.2` (Ignored in Enclave mode)
* Writes static DNS resolver configuration to `/mnt/scratch/merged/etc/resolv.conf`: `nameserver 10.0.2.3`.

---

## 4. Technical Rationale: External Chroot Execution

The function `runChroot` invokes BusyBox's external `/bin/busybox chroot` binary rather than making direct Go runtime `syscall.Chroot` calls:

```go
func runChroot(args ...string) error {
	chrootArgs := append([]string{"chroot", "/mnt/scratch/merged"}, args...)
	cmd := exec.Command("/mnt/scratch/merged/bin/busybox", chrootArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stdout
	return cmd.Run()
}
```

### Architectural Reason:
The Go runtime manages a M:N thread scheduler (M goroutines onto N OS threads). Linux system calls like `chroot`, `setns`, and `unshare` operate per OS thread, not per process or per goroutine. If a Go program calls `syscall.Chroot` on an OS thread:
1. The Go scheduler can migrate subsequent goroutines or execution steps to non-chrooted OS threads.
2. The chrooted OS thread can remain trapped in the modified root context when reassigned to unrelated runtime tasks.

By delegating container isolation execution to an external static C binary (`/mnt/scratch/merged/bin/busybox chroot`), LinuxWithSkates guarantees strict process boundary isolation and avoids Go runtime thread namespace corruption.

---

## 5. Command Processing & Reboot Cycle

1. **Readiness Handshake**: The engine writes `\n[VM_READY]\n` to standard output (mapped to serial console `ttyS0`).
2. **Stdin Stream Processing**: Reads commands line-by-line via `bufio.Scanner`.
3. **Execution**: Wraps incoming command strings into `/bin/sh -c "<command>"` executed inside the container jail.
4. **Termination**: Upon receiving the `"exit"` token or EOF, breaks out of the loop and issues `syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART)`. This immediately triggers hypervisor shutdown and releases host resources.
