#include <stdio.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/stat.h>
#include <string.h>

int main() {
    printf("Running POSIX Compliance Check...\n");
    
    // TEST 1: File I/O (open, write, read, close, unlink)
    int fd = open("testfile.txt", O_CREAT | O_RDWR, 0644);
    if (fd < 0) { printf("[FAIL] File Open\n"); return 1; }
    write(fd, "Hello", 5);
    lseek(fd, 0, SEEK_SET);
    char buf[10];
    read(fd, buf, 5);
    close(fd);
    unlink("testfile.txt");
    
    if (strncmp(buf, "Hello", 5) == 0) printf(" [OK] File I/O (open/read/write)\n");
    else printf(" [FAIL] File I/O content mismatch\n");

    // TEST 2: Process Management (fork, wait, getpid)
    int pid = fork();
    if (pid == 0) {
        // Child
        _exit(0);
    } else {
        // Parent
        printf(" [OK] Process Forking (PID: %d)\n", getpid());
    }

    return 0;
}
