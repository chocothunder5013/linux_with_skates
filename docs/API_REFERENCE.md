# Orchestrator HTTP API Reference & Protocol Specification

## 1. API Overview

The LinuxWithSkates Orchestrator provides a RESTful HTTP API listening on port `:8080`. It acts as the control plane for leasing warm microVM instances, injecting user payloads, and collecting execution results.

---

## 2. Request Handling Sequence

The following diagram illustrates how the Orchestrator processes an incoming execution request:

```mermaid
sequenceDiagram
    autonumber
    participant Client
    participant HTTP as executeHandler
    participant Pool as Warm VM Pool
    participant VM as WarmVM Instance
    participant Process as QEMU Child Process

    Client->>HTTP: POST /execute with TaskRequest JSON
    HTTP->>HTTP: Parse JSON TaskRequest and start timer
    
    alt Mode is faas
        HTTP->>Pool: Acquire VM from faasPool channel
    else Mode is enclave
        HTTP->>Pool: Acquire VM from enclavePool channel
    else Mode is invalid
        HTTP-->>Client: HTTP 400 Bad Request (Invalid mode)
    end

    Pool-->>HTTP: Return leased WarmVM pointer

    HTTP->>VM: Write command payload to Stdin pipe
    HTTP->>Process: Spawn async goroutine to scan Stdout stream

    alt Execution completes within timeout
        Process-->>HTTP: Output captured, process rebooted
        HTTP-->>Client: HTTP 200 OK (TaskResponse JSON)
    else Execution exceeds timeout deadline
        HTTP->>Process: Kill QEMU process (SIGKILL)
        HTTP-->>Client: HTTP 200 OK (TaskResponse JSON with Timeout Error)
    end
```

---

## 3. Endpoints

### 3.1 Execute Payload (`POST /execute`)

Dispatches a command payload to an isolated warm microVM and returns execution outputs.

* **URL**: `/execute`
* **Method**: `POST`
* **Content-Type**: `application/json`

#### Request Schema (`TaskRequest`)

| Field | Type | Required | Default | Description |
| --- | --- | --- | --- | --- |
| `mode` | String | Yes | N/A | Execution environment profile: `"faas"` (networked) or `"enclave"` (air-gapped). |
| `command` | String | Yes | N/A | The shell command or script to execute inside the microVM container. |
| `timeout` | Integer | No | `5` | Maximum execution duration in seconds. Must be > 0. |

#### Request JSON Example:
```json
{
  "mode": "faas",
  "command": "curl -s https://api.ipify.org && echo ''",
  "timeout": 5
}
```

#### Response Schema (`TaskResponse`)

| Field | Type | Description |
| --- | --- | --- |
| `output` | String | Standard output and standard error emitted by the executed command. |
| `error` | String | Error description message (present if timeout or execution failure occurred). |
| `execution_time_ms` | Integer | Total elapsed execution time measured in milliseconds from request receipt to response. |

#### Successful Response Example (`200 OK`):
```json
{
  "output": "203.0.113.42\n",
  "execution_time_ms": 38
}
```

#### Timeout Response Example (`200 OK`):
```json
{
  "output": "Processing data chunk 1...\n",
  "error": "Execution Timeout: Terminated after 5 seconds.",
  "execution_time_ms": 5003
}
```

#### Error Responses:
* `400 Bad Request`: Returned if `mode` is missing or invalid.
  ```text
  Invalid mode
  ```

---

## 4. Operational Modes Matrix

| Attribute | `faas` Mode | `enclave` Mode |
| --- | --- | --- |
| **Network Interface** | Enabled (`virtio-net-pci`) | Disabled (`-net none`) |
| **IP Address** | `10.0.2.15/24` | None |
| **Outbound Gateway** | `10.0.2.2` | N/A |
| **DNS Resolution** | Supported (`10.0.2.3`) | Disabled |
| **Primary Use Cases** | Web hooks, API integrations, data scraping | Untrusted code execution, cryptographic operations, sandboxing |

---

## 5. Usage Examples

### 5.1 cURL
```bash
curl -X POST http://localhost:8080/execute \
  -H "Content-Type: application/json" \
  -d '{
    "mode": "enclave",
    "command": "uname -a && uptime",
    "timeout": 3
  }'
```

### 5.2 Python
```python
import requests

payload = {
    "mode": "faas",
    "command": "ping -c 2 1.1.1.1",
    "timeout": 5
}

response = requests.post("http://localhost:8080/execute", json=payload)
data = response.json()

print(f"Execution Time: {data['execution_time_ms']} ms")
print("Output:")
print(data["output"])
```

### 5.3 Go
```go
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type TaskRequest struct {
	Mode    string `json:"mode"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

type TaskResponse struct {
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
	ExecTimeMs int64  `json:"execution_time_ms"`
}

func main() {
	reqBody, _ := json.Marshal(TaskRequest{
		Mode:    "enclave",
		Command: "ls -la /mnt/scratch/merged",
		Timeout: 2,
	})

	resp, err := http.Post("http://localhost:8080/execute", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var taskResp TaskResponse
	json.Unmarshal(body, &taskResp)

	fmt.Printf("Status: %d | Time: %d ms\nOutput:\n%s\n", resp.StatusCode, taskResp.ExecTimeMs, taskResp.Output)
}
```
