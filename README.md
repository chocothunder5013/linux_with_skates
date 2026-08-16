# LinuxWithSkates: High-Performance MicroVM Execution Engine

LinuxWithSkates is a lightweight Function-as-a-Service (FaaS) and isolated enclave execution engine built on hardware-assisted QEMU microVMs. It eliminates virtualization cold-start latencies by maintaining active background pools of pre-booted ("warm") virtual machines, reducing task initiation times from hundreds of milliseconds to under 40 milliseconds.

---

## Architecture at a Glance

```mermaid
flowchart TD
    Client["Client Request"] -->|"POST /execute"| Orchestrator["Orchestrator HTTP API (:8080)"]

    subgraph Memory_Channel_Pools ["Memory Channel Pools"]
        Orchestrator -->|"Pop Warm VM"| FaasPool["faasPool Channel (Networked)"]
        Orchestrator -->|"Pop Warm VM"| EnclavePool["enclavePool Channel (Air-Gapped)"]
    end

    subgraph QEMU_MicroVM_Instances ["QEMU MicroVM Instances"]
        FaasPool --> VM1["MicroVM instance (virtio-net)"]
        EnclavePool --> VM2["MicroVM instance (air-gapped)"]
    end

    subgraph MicroVM_PID1_Runtime ["MicroVM PID 1 Runtime"]
        VM1 --> Init1["Go PID 1 Init Engine"]
        VM2 --> Init2["Go PID 1 Init Engine"]
        Init1 --> Jail1["OverlayFS Container Jail (/mnt/scratch/merged)"]
        Init2 --> Jail2["OverlayFS Container Jail (/mnt/scratch/merged)"]
    end

    subgraph Asynchronous_Replenishment ["Asynchronous Replenishment"]
        Worker1["Background Replenisher"] -->|"Spawn QEMU"| FaasPool
        Worker2["Background Replenisher"] -->|"Spawn QEMU"| EnclavePool
    end
```

---

## Documentation Suite

For detailed technical specifications, design rationales, API definitions, and operational guides, consult the specialized documentation modules in the [`docs/`](file:///home/ishangupta/linux_with_skates/docs) directory:

| Module | Description |
| --- | --- |
| **[`docs/ARCHITECTURE.md`](file:///home/ishangupta/linux_with_skates/docs/ARCHITECTURE.md)** | System architecture, end-to-end sequence diagrams, state machines, OverlayFS storage models, and network isolation profiles. |
| **[`docs/INIT_ENGINE.md`](file:///home/ishangupta/linux_with_skates/docs/INIT_ENGINE.md)** | Technical specification of the custom Go PID 1 init daemon (`src/init.go`), virtual filesystem mounts, chroot execution rationale, and reboot routines. |
| **[`docs/API_REFERENCE.md`](file:///home/ishangupta/linux_with_skates/docs/API_REFERENCE.md)** | Complete HTTP API documentation for `/execute`, request/response schemas, JSON examples, execution modes, and language client code snippets. |
| **[`docs/BUILD_AND_DEPLOY.md`](file:///home/ishangupta/linux_with_skates/docs/BUILD_AND_DEPLOY.md)** | Prerequisites, compilation workflows, Makefile target matrix, systemd production configuration, and kernel/BusyBox configs. |
| **[`docs/TESTING_AND_COMPLIANCE.md`](file:///home/ishangupta/linux_with_skates/docs/TESTING_AND_COMPLIANCE.md)** | POSIX compliance suite (`src/compliance_test.c`), system call verification matrix, and performance benchmark latency metrics. |

---

## Directory Map

```text
linux_with_skates/
├── Makefile                     # Automation script for building BusyBox, Go init, and images
├── README.md                    # System documentation index and overview
├── configs/
│   ├── busybox.config           # Static BusyBox configuration file
│   └── kernel.config            # Minimal x86_64 Linux kernel configuration file
├── docs/                        # Comprehensive technical documentation suite
│   ├── API_REFERENCE.md         # HTTP API schema and client code samples
│   ├── ARCHITECTURE.md          # Architectural blueprints and execution flowcharts
│   ├── BUILD_AND_DEPLOY.md      # Toolchain instructions and systemd service setup
│   ├── INIT_ENGINE.md           # PID 1 init engine specification and chroot internals
│   └── TESTING_AND_COMPLIANCE.md# POSIX compliance test suite and latency benchmarks
├── orchestrator/
│   ├── go.mod                   # Go module definition for the HTTP API orchestrator
│   └── main.go                  # MicroVM pool orchestrator and HTTP server
└── src/
    ├── compliance_test.c        # POSIX compliance verification C program
    └── init.go                  # Custom PID 1 init engine source code
```

---

## Quick Start

### 1. Build System Artifacts

Ensure all prerequisites (Go, GCC, Make, QEMU, kernel source, and BusyBox source) are available in your environment, then execute:

```bash
make all
```

This generates:
* `init`: Statically compiled Go PID 1 initialization engine.
* `base.img`: 64MB Ext4 read-only operating system filesystem layer containing BusyBox binaries.
* `initramfs.cpio.gz`: Compressed initial RAM disk containing `/init`.

### 2. Start Orchestrator API Server

```bash
cd orchestrator
go run main.go
```

The orchestrator initializes background worker routines to pre-boot microVMs and listens on port `8080`.

### 3. Execute Workload Payload

Send an HTTP POST request to execute a command inside a warm microVM:

```bash
curl -X POST http://localhost:8080/execute \
  -H "Content-Type: application/json" \
  -d '{
    "mode": "faas",
    "command": "uname -a && uptime",
    "timeout": 5
  }'
```

#### Sample Response (`200 OK`):
```json
{
  "output": "Linux (none) 6.12.67 #1 SMP PREEMPT_DYNAMIC Wed Jan 28 14:00:00 UTC 2026 x86_64 GNU/Linux\n 15:00:00 up 0 min, load average: 0.00, 0.00, 0.00\n",
  "execution_time_ms": 35
}
```

---

## Core Features

* **Zero Cold-Start Latency**: Pre-boots microVMs into memory channel pools (`faasPool`, `enclavePool`), delivering sub-40ms execution response times.
* **Dual Execution Isolation Modes**:
  * `faas`: Networked profile with outbound Internet routing and DNS.
  * `enclave`: Completely air-gapped profile (`-net none`) for secure data processing.
* **Ephemeral OverlayFS Jail**: Combines read-only system binaries (`base.img`) with writable RAM scratchpads (`tmpfs`), guaranteeing pristine state for every task execution.
* **Go PID 1 Init Daemon**: Custom lightweight init binary handling block device attachment, network setup, stdin payload execution, and kernel reboot calls.
* **Automated Pool Replenishment**: Asynchronously spawns replacement microVM instances immediately upon payload completion.