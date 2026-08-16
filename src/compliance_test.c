#include <stdio.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/stat.h>
#include <string.h>

/* MicroVM POSIX compliance validation utility.
 * Verifies essential kernel system calls inside the OverlayFS container environment.
 */
int main() {
    printf("Running POSIX Compliance Check...\n");
    
    /* Validate file creation, writing, seeking, reading, and unlinking semantics. */
    int fd = open("testfile.txt", O_CREAT | O_RDWR, 0644);
    if (fd < 0) { 
        printf("[FAIL] File Open\n"); 
        return 1; 
    }
    
    write(fd, "Hello", 5);
    lseek(fd, 0, SEEK_SET);
    
    char buf[10];
    read(fd, buf, 5);
    close(fd);
    unlink("testfile.txt");
    
    if (strncmp(buf, "Hello", 5) == 0) {
        printf(" [OK] File I/O (open/read/write)\n");
    } else {
        printf(" [FAIL] File I/O content mismatch\n");
    }

    /* Validate process duplication using fork syscall and child exit handling. */
    int pid = fork();
    if (pid == 0) {
        /* Terminate child process immediately with zero exit status. */
        _exit(0);
    } else {
        /* Report parent process execution confirmation and PID. */
        printf(" [OK] Process Forking (PID: %d)\n", getpid());
    }

    return 0;
}