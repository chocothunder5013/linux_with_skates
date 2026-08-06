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

// WarmVM represents a pre-booted microVM waiting for a payload.
type WarmVM struct {
	Cmd     *exec.Cmd
	Stdin   io.WriteCloser
	Scanner *bufio.Scanner
}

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

// faasPool and enclavePool store our pre-booted VMs.
var faasPool = make(chan *WarmVM, 2)
var enclavePool = make(chan *WarmVM, 2)

// keepPoolFilled runs in the background to ensure we always have warm VMs ready.
func keepPoolFilled(mode string, pool chan *WarmVM) {
	for {
		log.Printf("[POOL] Pre-booting a new %s VM in the background...", mode)
		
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
		
		// Wait for the OS to finish booting before adding it to the pool.
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "[VM_READY]") {
				break
			}
		}

		// Park the booted VM in the channel.
		pool <- &WarmVM{
			Cmd:     cmd,
			Stdin:   stdin,
			Scanner: scanner,
		}
		log.Printf("[POOL] %s VM is warm and parked.", mode)
	}
}

func executeHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	var req TaskRequest
	json.NewDecoder(r.Body).Decode(&req)

	timeoutSecs := 5
	if req.Timeout > 0 { 
		timeoutSecs = req.Timeout 
	}

	// 1. Grab a pre-booted VM instantly instead of starting QEMU.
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

	// 2. Send the payload to the warm VM.
	payload := fmt.Sprintf("%s 2>&1\nexit\n", req.Command)
	vm.Stdin.Write([]byte(payload))

	var outputBuf bytes.Buffer
	done := make(chan struct{})

	// 3. Read the output until the VM self-terminates.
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

func main() {
	// Start the background pool workers
	go keepPoolFilled("faas", faasPool)
	go keepPoolFilled("enclave", enclavePool)
	http.HandleFunc("/execute", executeHandler)
	log.Println("LinuxWithSkates Orchestrator running on :8080...")
	log.Fatal(http.ListenAndServe(":8080", nil))
}