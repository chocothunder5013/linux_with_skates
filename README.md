# LinuxWithSkates Documentation

## 1. Overview and Architecture

LinuxWithSkates is a Serverless/Function-as-a-Service (FaaS) execution engine. It isolates workloads in QEMU microVMs and keeps a background pool of warm VMs to avoid cold starts.

It uses a split filesystem and a Go initialization binary (PID 1). Instead of loading a full OS into RAM, LinuxWithSkates boots from a tiny `initramfs` containing only the Go engine. The engine then mounts a read-only Ext4 BusyBox layer and a writable `tmpfs` RAM disk. User payloads run inside a `chroot` jail.

**Request Lifecycle**
```mermaid
sequenceDiagram
    autonumber
    participant Client
    participant Orchestrator
    participant VM_Pool
    participant QEMU_Hypervisor
    participant MicroVM as MicroVM (PID 1)

    Note over Orchestrator, MicroVM: Background Pre-boot Process
    Orchestrator->>QEMU_Hypervisor: Spawn QEMU process
    MicroVM-->>Orchestrator: Serial Handshake: [VM_READY]
    Orchestrator->>VM_Pool: Park VM in memory channel

    Note over Client, MicroVM: Execution Phase
    Client->>Orchestrator: POST /execute {mode, command}
    Orchestrator->>VM_Pool: Request warm VM
    VM_Pool-->>Orchestrator: Lease VM
    Orchestrator->>MicroVM: Inject payload via stdin
    MicroVM-->>Orchestrator: Return stdout/stderr stream
    Note over MicroVM: VM self-terminates via reboot syscall
    Orchestrator-->>Client: HTTP 200 JSON Response
    
    Orchestrator--)QEMU_Hypervisor: Async: Boot new VM to replenish pool
```

## 2. Directory Structure and Components

| Component | Description |
| --- | --- |
| `Makefile` | Build process for BusyBox, the init engine, and filesystem packing. |
| `configs/` | Build configurations for the Linux Kernel and BusyBox. |
| `src/init.go` | The PID 1 engine. Handles OverlayFS mounting, networking, and `chroot` execution. |
| `orchestrator/` | The API server that manages the VM pools and handles execution requests. |
| `initramfs.cpio.gz` | The root filesystem containing only the compiled `init` binary. |
| `base.img` | A 64MB read-only Ext4 filesystem with the compiled BusyBox binaries. |
| `src/compliance_test.c` | A POSIX compliance test suite to validate the execution environment. |

## 3. Build Instructions

### Prerequisites

You need the following installed on the host machine:

* Make
* GCC / Build Essential
* Go (1.26.5 or later)
* QEMU (`qemu-system-x86_64`)
* Source directories for `linux-6.12.67` and `busybox-1.36.1` extracted in the project root.

### Compilation

The `Makefile` manages the build pipeline. Run this in the project root:

```bash
make all
```

**Build Pipeline Breakdown:**

* **`make build-busybox`**: Compiles BusyBox statically and installs it into a local `rootfs` directory.
* **`make build-init`**: Compiles `src/init.go` as a static binary (`CGO_ENABLED=0`), so the microVM doesn't need dynamic libraries.
* **`make pack`**: Creates the 64MB Ext4 `base.img` with BusyBox and generates the `initramfs.cpio.gz` containing the Go init binary.

## 4. Running the Orchestrator

To start the API server and initialize the VM pools, run the main application:

```bash
cd orchestrator
go run main.go
```

The server binds to port 8080. It will log standard output as it boots QEMU processes in the background and parks them in the `faas` and `enclave` pools.

## 5. API Reference

### Execute Task

Executes a command inside an isolated microVM.

* **URL**: `/execute`
* **Method**: `POST`
* **Content-Type**: `application/json`

**Request Parameters**

| Field | Type | Required | Description |
| --- | --- | --- | --- |
| `mode` | String | Yes | Execution environment. Options: `faas` (networked) or `enclave` (air-gapped). |
| `command` | String | Yes | The shell command or script to execute. |
| `timeout` | Integer | No | Execution timeout in seconds (default is 5). |

**Example Request**

```json
{
    "mode": "faas",
    "command": "ls -la /mnt/scratch/merged",
    "timeout": 3
}
```

**Example Response**

```json
{
    "output": "total 4\ndrwxr-xr-x 3 root root 4096 Aug 6 10:00 .\n",
    "execution_time_ms": 42
}
```

## 6. Testing and Validation

The project includes a POSIX compliance suite (`src/compliance_test.c`) to test standard I/O, file manipulation, and process forking inside the OverlayFS `chroot` jail.

To test the environment:

1. Compile the test binary statically on the host.
2. Put the binary inside the microVM (either by embedding it in the `base.img` or downloading it via the `faas` network interface).
3. Send an API request to execute the binary. A successful run will output `[OK]` flags for all POSIX checks in the JSON response.