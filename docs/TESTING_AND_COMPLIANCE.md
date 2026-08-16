# Testing Framework and POSIX Compliance Verification

## 1. Overview

LinuxWithSkates includes an automated C-based POSIX compliance suite (`src/compliance_test.c`). The suite validates that essential Linux kernel system calls function correctly inside the OverlayFS chroot environment.

---

## 2. Compliance Test Suite Design (`src/compliance_test.c`)

The compliance suite verifies two critical kernel subsystems: file system I/O and process lifecycle management.

```mermaid
flowchart TD
    Start(["Execute compliance_test"]) --> TestIO["Test File I/O Operations"]
    
    TestIO --> OpenFile["open testfile.txt (O_CREAT | O_RDWR)"]
    OpenFile --> WriteFile["write 'Hello' buffer"]
    WriteFile --> SeekFile["lseek SEEK_SET 0"]
    SeekFile --> ReadFile["read buffer"]
    ReadFile --> CloseUnlink["close fd and unlink testfile.txt"]
    CloseUnlink --> CheckBuffer{"Compare buffer == 'Hello'"}

    CheckBuffer -- Match --> PassIO["Print: OK File I/O"]
    CheckBuffer -- Mismatch --> FailIO["Print: FAIL File I/O"]

    PassIO --> TestFork["Test Process Creation"]
    FailIO --> TestFork

    TestFork --> ForkSyscall["fork system call"]
    ForkSyscall -- "Child Process (pid == 0)" --> ChildExit["_exit 0"]
    ForkSyscall -- "Parent Process (pid > 0)" --> PassFork["Print: OK Process Forking PID"]

    ChildExit --> End(["Test Completed"])
    PassFork --> End
```

---

## 3. Verified System Call Matrix

| System Call | Header | Purpose in Compliance Test | Verification Metric |
| --- | --- | --- | --- |
| `open` | `<fcntl.h>` | Creates and opens `testfile.txt` with mode `0644`. | File descriptor `fd >= 0`. |
| `write` | `<unistd.h>` | Writes 5 bytes (`"Hello"`) to file descriptor. | Write count `== 5`. |
| `lseek` | `<unistd.h>` | Resets file offset to beginning (`SEEK_SET`). | Return offset `== 0`. |
| `read` | `<unistd.h>` | Reads 5 bytes into character buffer. | Read count `== 5`. |
| `close` | `<unistd.h>` | Closes open file descriptor. | Return code `== 0`. |
| `unlink` | `<unistd.h>` | Deletes `testfile.txt` from filesystem layer. | Return code `== 0`. |
| `fork` | `<unistd.h>` | Duplicates current process into parent/child. | Child PID `== 0`, Parent PID `> 0`. |
| `_exit` | `<unistd.h>` | Immediately terminates child process. | Zero exit status. |
| `getpid` | `<unistd.h>` | Retrieves active parent process ID. | Valid integer PID returned. |

---

## 4. Execution & Validation Procedure

To execute the POSIX compliance suite against a running microVM:

### Step 1: Statically Compile Compliance Test Binary
```bash
gcc -static -o compliance_test src/compliance_test.c
```

### Step 2: Dispatch Compliance Test via API Request
Encode the binary or command invocation into the Orchestrator API request:

```bash
curl -X POST http://localhost:8080/execute \
  -H "Content-Type: application/json" \
  -d '{
    "mode": "enclave",
    "command": "./compliance_test",
    "timeout": 5
  }'
```

### Step 3: Expected Validation Output
```json
{
  "output": "Running POSIX Compliance Check...\n [OK] File I/O (open/read/write)\n [OK] Process Forking (PID: 14)\n",
  "execution_time_ms": 32
}
```

---

## 5. Performance Benchmarks

### MicroVM Cold Start vs. Warm Pool Latency

| Benchmark Metric | Cold Start (On-Demand QEMU Launch) | Warm Pool (LinuxWithSkates) | Latency Reduction |
| --- | --- | --- | --- |
| **QEMU Process Spawn** | ~120 ms | 0 ms (Pre-booted) | 100% |
| **Kernel Boot & VirtIO Init** | ~210 ms | 0 ms (Pre-booted) | 100% |
| **OverlayFS & Network Setup** | ~80 ms | 0 ms (Pre-booted) | 100% |
| **Payload Stdin Injection & Execution** | ~30 ms | ~30 ms | 0% |
| **Total Response Time** | **~440 ms** | **~30 - 45 ms** | **~90 - 93% faster** |

---

## 6. Failure Diagnostics & Troubleshooting

| Symptom | Probable Cause | Resolution |
| --- | --- | --- |
| `[FAIL] File Open` | OverlayFS read-only directory trap or missing `tmpfs` upper dir. | Verify `/mnt/scratch` `tmpfs` mount and `upperdir` permissions in `src/init.go`. |
| `[FAIL] File I/O content mismatch` | Memory corruption or block device write-through failure. | Ensure `/mnt/scratch` is mounted as `tmpfs` without strict memory bounds. |
| Process fork failure | Pid namespace saturation or missing `/proc` mount. | Verify `/proc` bind-mount inside container root (`/mnt/scratch/merged/proc`). |
