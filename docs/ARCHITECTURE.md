# System Architecture and Core Design Specifications

## 1. Executive Summary

LinuxWithSkates is a lightweight Function-as-a-Service (FaaS) and secure code execution engine built on hardware-assisted QEMU microVM isolation. Designed to resolve the cold-start latency problem inherent to virtualization-based serverless environments, LinuxWithSkates maintains background pools of pre-booted ("warm") microVMs ready to accept payloads immediately.

Workloads execute inside a multi-layered, containerized filesystem utilizing Linux OverlayFS mounted over a read-only base system layer and backed by ephemeral RAM scratchpads.

---

## 2. High-Level System Architecture

The following diagram illustrates the structural architecture and interaction boundaries between the external client, the HTTP orchestrator, the microVM warm pools, and the underlying QEMU hypervisors.

```mermaid
flowchart TD
    Client["Client Application"] -->|"HTTP POST /execute"| Orchestrator["Orchestrator HTTP API Server"]

    subgraph Orchestrator_Process_Space ["Orchestrator Process Space"]
        Orchestrator -->|"Request Lease"| PoolManager["Pool Management Subsystem"]
        PoolManager -->|"Lease FaaS VM"| FaasChan["faasPool Channel"]
        PoolManager -->|"Lease Enclave VM"| EnclaveChan["enclavePool Channel"]

        subgraph Background_Worker_Routines ["Background Worker Routines"]
            FaasWorker["FaaS Pool Replenisher"] -->|"Push Warm VM"| FaasChan
            EnclaveWorker["Enclave Pool Replenisher"] -->|"Push Warm VM"| EnclaveChan
        end
    end

    subgraph QEMU_Hypervisor_Layer ["QEMU Hypervisor Layer"]
        FaasWorker -->|"Spawn QEMU -net virtio"| FaasVM["Networked MicroVM Process"]
        EnclaveWorker -->|"Spawn QEMU -net none"| EnclaveVM["Air-Gapped MicroVM Process"]
    end

    subgraph MicroVM_Internal_Runtime ["MicroVM Internal Runtime"]
        FaasVM -->|"Serial Stdin/Stdout"| InitEngine1["Go PID 1 Init Engine"]
        EnclaveVM -->|"Serial Stdin/Stdout"| InitEngine2["Go PID 1 Init Engine"]
        InitEngine1 -->|"Execute inside Chroot"| Container1["OverlayFS Container Environment"]
        InitEngine2 -->|"Execute inside Chroot"| Container2["OverlayFS Container Environment"]
    end
```

---

## 3. End-to-End Execution Sequence

The complete lifecycle of an execution request spans background microVM initialization, payload dispatch, execution inside the container jail, output collection, and automatic microVM replenishment.

```mermaid
sequenceDiagram
    autonumber
    participant Client
    participant API as Orchestrator API
    participant Pool as Warm VM Pool
    participant QEMU as QEMU Hypervisor
    participant Init as MicroVM PID 1 Init

    rect rgb(240, 244, 248)
        Note over API, Init: Phase 1 - Background Pre-boot (Asynchronous)
        API->>QEMU: Launch QEMU process with bzImage, initramfs, and base.img
        QEMU->>Init: Kernel boots and executes /init binary
        Init->>Init: Mount /proc, /sys, /dev, virtio ext4, tmpfs OverlayFS
        Init-->>QEMU: Output serial handshake token: [VM_READY]
        QEMU-->>Pool: Park active WarmVM struct in buffered channel
    end

    rect rgb(244, 248, 240)
        Note over Client, Init: Phase 2 - Payload Execution
        Client->>API: POST /execute (mode, command, timeout)
        API->>Pool: Read WarmVM from channel pool
        Pool-->>API: Grant VM instance
        API->>Init: Write payload string via Stdin
        Init->>Init: Run chroot /mnt/scratch/merged /bin/sh -c command
        Init-->>API: Stream Stdout/Stderr via serial pipe
        Init->>Init: Trigger syscall.Reboot(RESTART)
        QEMU->>API: Process exits
        API-->>Client: HTTP 200 OK JSON (output, execution_time_ms)
    end

    rect rgb(248, 240, 244)
        Note over API, QEMU: Phase 3 - Pool Replenishment
        API->>QEMU: Async worker spawns new replacement QEMU microVM
    end
```

---

## 4. MicroVM Lifecycle State Machine

Each microVM transitions through strict lifecycle states from instantiation to shutdown:

```mermaid
stateDiagram-v2
    [*] --> Spawning: QEMU command execution
    Spawning --> KernelBoot: Loading bzImage and initramfs
    KernelBoot --> InitExecution: Go PID 1 init starts
    InitExecution --> FilesystemSetup: Mount /proc, /sys, OverlayFS
    FilesystemSetup --> HandshakeEmitted: Write VM_READY to Stdout
    HandshakeEmitted --> WarmParked: Parked in Go Channel Pool
    WarmParked --> Leased: Retrieved by HTTP Handler
    Leased --> ExecutingPayload: Inject Stdin Payload
    ExecutingPayload --> OutputCaptured: Capture Output Stream
    ExecutingPayload --> TimeoutKilled: Execution Deadline Exceeded
    OutputCaptured --> Rebooting: Issue reboot syscall
    TimeoutKilled --> ProcessKilled: Process SIGKILL issued
    Rebooting --> Terminated: Process Exit
    ProcessKilled --> Terminated: Process Exit
    Terminated --> [*]
```

---

## 5. Storage and Filesystem Architecture

LinuxWithSkates uses a split filesystem architecture that decouples the immutable operating system binaries from transient execution state.

```mermaid
flowchart TD
    subgraph Host_Storage ["Host Storage"]
        BaseImg["base.img (Ext4 Read-Only Image)"]
        InitRamFs["initramfs.cpio.gz (Compressed CPIO)"]
    end

    subgraph MicroVM_Kernel_Space ["MicroVM Kernel Space"]
        InitRamFs -->|"Boot Rootfs"| InitRamFsMount["/ (Rootfs initramfs)"]
        BaseImg -->|"Attach via VirtIO"| DevVda["/dev/vda"]
    end

    subgraph Init_Engine_File_Mount_Hierarchy ["Init Engine File Mount Hierarchy"]
        DevVda -->|"Mount Ext4 Read-Only"| LowerDir["/mnt/lower"]
        TmpFs["tmpfs RAM Disk"] -->|"Mount Writable"| Scratch["/mnt/scratch"]

        Scratch --> UpperDir["/mnt/scratch/upper"]
        Scratch --> WorkDir["/mnt/scratch/work"]
        Scratch --> MergedDir["/mnt/scratch/merged"]

        LowerDir -->|"lowerdir"| OverlayFS["OverlayFS Union Mount"]
        UpperDir -->|"upperdir"| OverlayFS
        WorkDir -->|"workdir"| OverlayFS

        OverlayFS --> MergedDir
    end

    subgraph Container_Mount_Bindings ["Container Mount Bindings"]
        Proc["/proc"] -->|"Bind Mount"| MergedProc["/mnt/scratch/merged/proc"]
        Sys["/sys"] -->|"Bind Mount"| MergedSys["/mnt/scratch/merged/sys"]
        Dev["/dev"] -->|"Bind Mount"| MergedDev["/mnt/scratch/merged/dev"]
    end
```

### Filesystem Layer Specifications:

| Mount Point | Storage Source | Access Mode | Purpose |
| --- | --- | --- | --- |
| `/` | `initramfs.cpio.gz` | Read-Write (RAM) | Minimal boot environment containing only the Go `/init` binary. |
| `/mnt/lower` | `/dev/vda` (`base.img`) | Read-Only (Ext4) | Immutable OS layer containing BusyBox binaries and libraries. |
| `/mnt/scratch` | `tmpfs` | Read-Write (RAM) | Ephemeral memory storage for OverlayFS upper/work directories. |
| `/mnt/scratch/merged` | `overlay` | Read-Write (Union) | Combined root filesystem jail presented to user payloads. |
| `/mnt/scratch/merged/proc` | `/proc` | Bind Mount | Exposes kernel process information inside the container. |
| `/mnt/scratch/merged/sys` | `/sys` | Bind Mount | Exposes kernel system objects inside the container. |
| `/mnt/scratch/merged/dev` | `/dev` | Bind Mount | Exposes device nodes inside the container. |

---

## 6. Network Isolation Modes

LinuxWithSkates supports two explicit isolation profiles configured during QEMU instantiation:

### FaaS Mode (Networked)
* **QEMU Networking Flags**: `-netdev user,id=n1 -device virtio-net-pci,netdev=n1`
* **Internal IP Allocation**: `10.0.2.15/24`
* **Default Gateway**: `10.0.2.2`
* **DNS Resolver**: `10.0.2.3` (`/etc/resolv.conf`)
* **Use Case**: Serverless functions requiring external outbound HTTP/TCP network connectivity.

### Enclave Mode (Air-Gapped)
* **QEMU Networking Flags**: `-net none`
* **Internal IP Allocation**: None (loopback `127.0.0.1` only)
* **Default Gateway**: Unconfigured
* **DNS Resolver**: Unconfigured
* **Use Case**: Secure compute, untrusted code evaluation, and sensitive data processing where external network access must be strictly forbidden.
