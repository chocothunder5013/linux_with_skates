# Build configuration and QEMU targets.
KERNEL_DIR = linux-6.12.67
BUSYBOX_DIR = busybox-1.36.1
ROOTFS = rootfs
SRC = src

# QEMU boot and kernel settings.
QEMU_FLAGS = -kernel $(KERNEL_DIR)/arch/x86/boot/bzImage \
             -initrd initramfs.cpio.gz \
             -display none \
             -serial stdio \
             -no-reboot \
             -append "console=ttyS0 rdinit=/init quiet tsc=reliable no_timer_check"

.PHONY: all clean run build-busybox build-init pack

all: build-busybox build-init pack

# Install BusyBox to rootfs.
build-busybox:
	@echo "Installing BusyBox..."
	mkdir -p $(ROOTFS)
	cp configs/busybox.config $(BUSYBOX_DIR)/.config
	cd $(BUSYBOX_DIR) && make -j$$(nproc)
	cd $(BUSYBOX_DIR) && make CONFIG_PREFIX=../$(ROOTFS) install

# Compile the Go init binary.
build-init:
	@echo "Compiling Go init engine..."
	# Compile the Go binary statically so it runs without libraries.
	cd $(SRC) && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o ../init init.go

# Pack the filesystems.
pack:
	@echo "Creating base.img (Ext4 Read-Only OS layer)..."
	# Create a 64MB empty image.
	dd if=/dev/zero of=base.img bs=1M count=64
	# Format as ext4 and copy the rootfs contents.
	mkfs.ext4 -d $(ROOTFS) base.img
	
	@echo "Creating tiny initramfs (Go engine only)..."
	# Create an initramfs containing the Go init binary.
	echo "init" | cpio -o -H newc | gzip > initramfs.cpio.gz

# Clean build artifacts.
clean:
	rm -f initramfs.cpio.gz base.img init
	rm -rf $(ROOTFS)/*