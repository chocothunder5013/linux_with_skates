package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// runChroot uses BusyBox to chroot the command, which avoids
// Go's multithreading OS-thread issues.
func runChroot(args ...string) error {
	chrootArgs := append([]string{"chroot", "/mnt/scratch/merged"}, args...)
	cmd := exec.Command("/mnt/scratch/merged/bin/busybox", chrootArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stdout
	return cmd.Run()
}

func main() {
	// Mount virtual filesystems.
	os.MkdirAll("/proc", 0755)
	os.MkdirAll("/sys", 0755)
	os.MkdirAll("/dev", 0755)

	syscall.Mount("proc", "/proc", "proc", 0, "")
	syscall.Mount("sysfs", "/sys", "sysfs", 0, "")
	syscall.Mount("devtmpfs", "/dev", "devtmpfs", 0, "")

	// Wait for the virtual hard drive (up to 2 seconds).
	for i := 0; i < 20; i++ {
		if _, err := os.Stat("/dev/vda"); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	// Mount the read-only base OS.
	os.MkdirAll("/mnt/lower", 0755)
	syscall.Mount("/dev/vda", "/mnt/lower", "ext4", syscall.MS_RDONLY, "")

	// Mount the writable RAM scratchpad.
	os.MkdirAll("/mnt/scratch", 0755)
	syscall.Mount("tmpfs", "/mnt/scratch", "tmpfs", 0, "")

	os.MkdirAll("/mnt/scratch/upper", 0755)
	os.MkdirAll("/mnt/scratch/work", 0755)
	os.MkdirAll("/mnt/scratch/merged", 0755)

	// Combine them using OverlayFS.
	overlayOpts := "lowerdir=/mnt/lower,upperdir=/mnt/scratch/upper,workdir=/mnt/scratch/work"
	syscall.Mount("overlay", "/mnt/scratch/merged", "overlay", 0, overlayOpts)

	// Bind mount /proc, /sys, and /dev into the container so user processes can access them.
	os.MkdirAll("/mnt/scratch/merged/proc", 0755)
	os.MkdirAll("/mnt/scratch/merged/sys", 0755)
	os.MkdirAll("/mnt/scratch/merged/dev", 0755)

	syscall.Mount("/proc", "/mnt/scratch/merged/proc", "", syscall.MS_BIND, "")
	syscall.Mount("/sys", "/mnt/scratch/merged/sys", "", syscall.MS_BIND, "")
	syscall.Mount("/dev", "/mnt/scratch/merged/dev", "", syscall.MS_BIND, "")

	// Configure networking via chroot.
	runChroot("/sbin/ifconfig", "lo", "127.0.0.1", "up")
	runChroot("/sbin/ifconfig", "eth0", "10.0.2.15", "netmask", "255.255.255.0", "up")
	runChroot("/sbin/route", "add", "default", "gw", "10.0.2.2")

	os.MkdirAll("/mnt/scratch/merged/etc", 0755)
	os.WriteFile("/mnt/scratch/merged/etc/resolv.conf", []byte("nameserver 10.0.2.3\n"), 0644)

	// Send the readiness handshake.
	fmt.Print("\n[VM_READY]\n")

	// Process user commands.
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		cmdStr := strings.TrimSpace(scanner.Text())
		if cmdStr == "" {
			continue
		}
		if cmdStr == "exit" {
			break
		}

		// Execute the user command inside the OverlayFS container.
		err := runChroot("/bin/sh", "-c", cmdStr)
		if err != nil {
			fmt.Printf("[ERROR] Failed to execute: %v\n", err)
		}
	}

	syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART)
}