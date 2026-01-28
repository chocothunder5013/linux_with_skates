# JetLang OS - Makefile

# Paths
KERNEL_DIR = linux-6.12.67
BUSYBOX_DIR = busybox-1.36.1
ROOTFS = rootfs
SRC = src

# Boot Settings (Update LPJ with your number!)
QEMU_FLAGS = -kernel $(KERNEL_DIR)/arch/x86/boot/bzImage \
             -initrd initramfs.cpio.gz \
             -nographic \
             -append "console=ttyS0 rdinit=/init quiet tsc=reliable no_timer_check"

.PHONY: all clean run build-init pack

all: build-init pack run

# 1. Compile the Init Process
build-init:
	@echo "Compiling init..."
	gcc -static $(SRC)/init.c -o $(ROOTFS)/init

# 2. Package the Filesystem
pack:
	@echo "Packing initramfs..."
	cd $(ROOTFS) && find . | cpio -o -H newc | gzip > ../initramfs.cpio.gz

# 3. Boot QEMU
run:
	@echo "Booting JetLang OS..."
	qemu-system-x86_64 $(QEMU_FLAGS)

# Clean up artifacts (Be careful, this deletes the image!)
clean:
	rm -f initramfs.cpio.gz
	rm -f $(ROOTFS)/init
