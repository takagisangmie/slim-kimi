package tools

import (
	"context"
	"crypto/rand"
	"fmt"
	"os/exec"
	"slim-kimi/internal/security"
	"strings"
	"sync"
	"time"
)

type Jobs struct {
	mu   sync.Mutex
	jobs map[string]*Job
}
type Job struct {
	ID   string
	mu   sync.Mutex
	out  strings.Builder
	done chan struct{}
	stop func()
	err  error
}

func (j *Job) Write(b []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.out.Write(b[:min(len(b), max(0, 1000000-j.out.Len()))])
	return len(b), nil
}
func (j *Job) Output() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return security.Redact(j.out.String())
}
func (j *Job) Running() bool {
	select {
	case <-j.done:
		return false
	default:
		return true
	}
}
func (j *Job) Status() string {
	if j.Running() {
		return j.ID + " running"
	}
	if j.err != nil {
		return fmt.Sprintf("%s failed: %v", j.ID, j.err)
	}
	return j.ID + " completed"
}
func (j *Job) Wait(ctx context.Context, d time.Duration) (string, error) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		j.Stop()
		return "", ctx.Err()
	case <-j.done:
		return j.Output(), j.err
	case <-timer.C:
		return j.ID + " running in background", nil
	}
}
func (j *Job) Stop() { j.stop(); <-j.done }
func (s *Jobs) Start(dir, line string) (*Job, error) {
	cmd := shell(line)
	cmd.Dir = dir
	return s.launch(cmd)
}
func (s *Jobs) launch(cmd *exec.Cmd) (*Job, error) {
	j := &Job{ID: rand.Text()[:10], done: make(chan struct{})}
	cmd.Env = security.Env()
	cmd.Stdout = j
	cmd.Stderr = j
	cmd.WaitDelay = time.Second
	bind, release, e := processControl(cmd)
	if e != nil {
		return nil, e
	}
	if e = cmd.Start(); e != nil {
		release()
		return nil, e
	}
	j.stop = sync.OnceFunc(func() { release(); _ = cmd.Process.Kill() })
	if e = bind(); e != nil {
		j.stop()
		cmd.Wait()
		return nil, e
	}
	s.mu.Lock()
	if s.jobs == nil {
		s.jobs = map[string]*Job{}
	}
	s.jobs[j.ID] = j
	s.mu.Unlock()
	go func() { j.err = cmd.Wait(); j.stop(); close(j.done) }()
	return j, nil
}
func (s *Jobs) Get(id string) *Job { s.mu.Lock(); defer s.mu.Unlock(); return s.jobs[id] }
func (s *Jobs) List() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var b strings.Builder
	for _, j := range s.jobs {
		fmt.Fprintln(&b, j.Status())
	}
	return b.String()
}
func (s *Jobs) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		j.Stop()
	}
}
func ShellName() string { return shellDescription }
