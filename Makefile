# Target path configuration for Linux kernel image, BusyBox distribution, staging rootfs, and source code.
KERNEL_DIR = linux-6.12.67
BUSYBOX_DIR = busybox-1.36.1
ROOTFS = rootfs
SRC = src

# QEMU hypervisor flags for manual interactive kernel execution and console output redirection.
QEMU_FLAGS = -kernel $(KERNEL_DIR)/arch/x86/boot/bzImage \
             -initrd initramfs.cpio.gz \
             -display none \
             -serial stdio \
             -no-reboot \
             -append "console=ttyS0 rdinit=/init quiet tsc=reliable no_timer_check"

.PHONY: all clean run build-busybox build-init pack

# Primary target to execute complete build sequence for BusyBox, Go init, and filesystem packing.
all: build-busybox build-init pack

# Target to compile BusyBox statically using configured options and stage compiled tools in rootfs.
build-busybox:
	@echo "Installing BusyBox..."
	mkdir -p $(ROOTFS)
	cp configs/busybox.config $(BUSYBOX_DIR)/.config
	cd $(BUSYBOX_DIR) && make -j$$(nproc)
	cd $(BUSYBOX_DIR) && make CONFIG_PREFIX=../$(ROOTFS) install

# Target to compile Go init binary statically without CGO dependencies for initial RAM disk boot.
build-init:
	@echo "Compiling Go init engine..."
	cd $(SRC) && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o ../init init.go

# Target to construct Ext4 read-only base image and compressed cpio initramfs archive.
pack:
	@echo "Creating base.img (Ext4 Read-Only OS layer)..."
	dd if=/dev/zero of=base.img bs=1M count=64
	mkfs.ext4 -d $(ROOTFS) base.img
	
	@echo "Creating tiny initramfs (Go engine only)..."
	echo "init" | cpio -o -H newc | gzip > initramfs.cpio.gz

# Target to remove generated rootfs contents, base image, initramfs archive, and binary artifacts.
clean:
	rm -f initramfs.cpio.gz base.img init
	rm -rf $(ROOTFS)/*