#include <stdio.h>
#include <stdlib.h>
#include <unistd.h>
#include <sys/mount.h>
#include <time.h>
#include <sys/syscall.h>

// If CLOCK_BOOTTIME isn't defined in your headers, use the raw ID
#ifndef CLOCK_BOOTTIME
#define CLOCK_BOOTTIME 7
#endif

int main() {
    // 1. Mount essential filesystems immediately
    // The kernel needs these to function properly
    if (mount("none", "/proc", "proc", 0, NULL) != 0) {
        perror("mount /proc failed");
    }
    if (mount("none", "/sys", "sysfs", 0, NULL) != 0) {
        perror("mount /sys failed");
    }

    // 2. Measure Boot Time
    // We get the time elapsed since the kernel started booting
    struct timespec t;
    if (syscall(SYS_clock_gettime, CLOCK_BOOTTIME, &t) == 0) {
        printf("\n[ SUCCESS ] Kernel handed over control in: %ld.%03ld seconds\n", 
               t.tv_sec, t.tv_nsec / 1000000);
    } else {
        printf("\n[ ERROR ] Could not read boot time.\n");
    }

    printf("Welcome to JetLang OS (5.3MB Edition)!\n");
    printf("--------------------------------------\n");

    // 3. Drop to Shell
    // We execute /bin/sh. If this returns, something went wrong.
    char *argv[] = { "/bin/sh", NULL };
    char *envp[] = { "PATH=/bin:/usr/bin:/sbin", "TERM=linux", NULL };
    
    execve("/bin/sh", argv, envp);

    // We should never reach here
    perror("execve failed");
    while(1) {}
    return 1;
}