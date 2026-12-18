//go:build !windows

package tools

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestUnixGroupKillsDescendant(t *testing.T) {
	var jobs Jobs
	defer jobs.Close()
	j, e := jobs.Start(t.TempDir(), `sleep 45 & printf '%s %s\n' "$$" "$!"; wait`)
	if e != nil {
		t.Fatal(e)
	}
	if out, e := j.Wait(t.Context(), time.Millisecond); e != nil || !strings.Contains(out, "background") {
		t.Fatal(out, e)
	}
	deadline := time.Now().Add(8 * time.Second)
	for !strings.Contains(j.Output(), "\n") && time.Now().Before(deadline) && j.Running() {
		time.Sleep(25 * time.Millisecond)
	}
	var parent, child int
	if _, e := fmt.Sscan(j.Output(), &parent, &child); e != nil || child <= 0 {
		t.Fatal(j.Output(), e)
	}
	if pg, e := syscall.Getpgid(child); e != nil || pg != parent {
		t.Fatal(parent, pg, e)
	}
	j.Stop()
	for time.Now().Before(deadline) {
		if syscall.Kill(child, 0) == syscall.ESRCH {
			return
		}
		stat, _ := exec.Command("ps", "-o", "stat=", "-p", fmt.Sprint(child)).Output()
		if strings.HasPrefix(strings.TrimSpace(string(stat)), "Z") {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("process group left live child")
}
