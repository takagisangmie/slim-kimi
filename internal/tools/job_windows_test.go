package tools

import (
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWindowsJobKillsDescendant(t *testing.T) {
	var jobs Jobs
	defer jobs.Close()
	j, e := jobs.Start(t.TempDir(), `$p=Start-Process -WindowStyle Hidden -FilePath "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -ArgumentList '-NoProfile -Command Start-Sleep -Seconds 45' -PassThru; [Console]::WriteLine($p.Id); Start-Sleep -Seconds 45`)
	if e != nil {
		t.Fatal(e)
	}
	if out, e := j.Wait(t.Context(), time.Millisecond); e != nil || !strings.Contains(out, "background") {
		t.Fatal(out, e)
	}
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(j.Output(), "\n") && time.Now().Before(deadline) && j.Running() {
		time.Sleep(25 * time.Millisecond)
	}
	pid, e := strconv.Atoi(strings.TrimSpace(j.Output()))
	if e != nil || pid <= 0 {
		t.Fatal(j.Output(), e)
	}
	h, e := syscall.OpenProcess(0x100000, false, uint32(pid))
	if e != nil {
		t.Fatal(e)
	}
	defer syscall.CloseHandle(h)
	if v, _ := syscall.WaitForSingleObject(h, 0); v != syscall.WAIT_TIMEOUT {
		t.Fatal("child exited before job close")
	}
	j.Stop()
	if v, e := syscall.WaitForSingleObject(h, 5000); e != nil || v != syscall.WAIT_OBJECT_0 {
		t.Fatal("job left live child", v, e)
	}
}
