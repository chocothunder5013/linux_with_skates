package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// WarmVM encapsulates an active, pre-booted QEMU microVM process and its I/O streams.
type WarmVM struct {
	Cmd     *exec.Cmd
	Stdin   io.WriteCloser
	Scanner *bufio.Scanner
}

// TaskRequest defines the JSON payload schema for client execution requests.
type TaskRequest struct {
	Mode    string `json:"mode"`
	Command string `json:"command"`
	Timeout int    `json:"timeout,omitempty"`
}

// TaskResponse defines the JSON response schema containing execution results and metrics.
type TaskResponse struct {
	Output     string `json:"output"`
	Error      string `json:"error,omitempty"`
	ExecTimeMs int64  `json:"execution_time_ms"`
}

// faasPool holds pre-booted networked microVM instances for standard FaaS tasks.
// enclavePool holds pre-booted air-gapped microVM instances for secure tasks.
var faasPool = make(chan *WarmVM, 2)
var enclavePool = make(chan *WarmVM, 2)

// keepPoolFilled manages background pre-booting of microVM instances to maintain pool depth.
func keepPoolFilled(mode string, pool chan *WarmVM) {
	for {
		log.Printf("[POOL] Pre-booting a new %s VM in the background...", mode)
		
		// Configure base QEMU parameters for minimal resource overhead and console redirection.
		qemuArgs := []string{
			"-display", "none",
			"-serial", "stdio",
			"-no-reboot",
			"-kernel", "../linux-6.12.67/arch/x86/boot/bzImage",
			"-initrd", "../initramfs.cpio.gz",
			"-drive", "file=../base.img,format=raw,readonly=on,if=virtio",
			"-append", "console=ttyS0 rdinit=/init quiet tsc=reliable no_timer_check",
			"-m", "128M",
		}

		// Configure network devices based on operational mode (networked vs air-gapped).
		if mode == "faas" {
			qemuArgs = append(qemuArgs, "-netdev", "user,id=n1", "-device", "virtio-net-pci,netdev=n1")
		} else {
			qemuArgs = append(qemuArgs, "-net", "none")
		}

		cmd := exec.Command("qemu-system-x86_64", qemuArgs...)
		stdin, _ := cmd.StdinPipe()
		stdout, _ := cmd.StdoutPipe()
		
		if err := cmd.Start(); err != nil {
			log.Printf("[ERROR] Failed to boot %s VM: %v", mode, err)
			time.Sleep(1 * time.Second)
			continue
		}

		scanner := bufio.NewScanner(stdout)
		
		// Wait for PID 1 readiness token over serial stream before parking VM in pool.
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "[VM_READY]") {
				break
			}
		}

		// Deposit initialized VM instance into targeted channel pool.
		pool <- &WarmVM{
			Cmd:     cmd,
			Stdin:   stdin,
			Scanner: scanner,
		}
		log.Printf("[POOL] %s VM is warm and parked.", mode)
	}
}

// executeHandler handles HTTP POST execution requests, dispatches payloads to warm VMs, and returns stdout.
func executeHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req TaskRequest
	json.NewDecoder(r.Body).Decode(&req)

	timeoutSecs := 5
	if req.Timeout > 0 { 
		timeoutSecs = req.Timeout 
	}

	// Retrieve pre-booted microVM from requested pool.
	var vm *WarmVM
	if req.Mode == "faas" {
		vm = <-faasPool
	} else if req.Mode == "enclave" {
		vm = <-enclavePool
	} else {
		http.Error(w, "Invalid mode", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSecs)*time.Second)
	defer cancel()

	// Write shell command payload to VM standard input.
	payload := fmt.Sprintf("%s 2>&1\nexit\n", req.Command)
	vm.Stdin.Write([]byte(payload))

	var outputBuf bytes.Buffer
	done := make(chan struct{})

	// Asynchronously capture stdout until VM process terminates or reboots.
	go func() {
		for vm.Scanner.Scan() {
			line := vm.Scanner.Text()
			if strings.Contains(line, req.Command) || line == "exit" || strings.HasPrefix(line, "reboot:") {
				continue
			}
			outputBuf.WriteString(line + "\n")
		}
		vm.Cmd.Wait()
		close(done)
	}()

	var resp TaskResponse

	// Await completion or enforce configured execution deadline.
	select {
	case <-done:
		resp.Output = outputBuf.String()
	case <-ctx.Done():
		vm.Cmd.Process.Kill()
		resp.Error = fmt.Sprintf("Execution Timeout: Terminated after %d seconds.", timeoutSecs)
	}

	resp.ExecTimeMs = time.Since(start).Milliseconds()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// main initializes worker pools and starts the orchestrator HTTP server.
func main() {
	// Launch background goroutines to maintain warm VM pools.
	go keepPoolFilled("faas", faasPool)
	go keepPoolFilled("enclave", enclavePool)
	http.HandleFunc("/execute", executeHandler)
	log.Println("LinuxWithSkates Orchestrator running on :8080...")
	log.Fatal(http.ListenAndServe(":8080", nil))
}