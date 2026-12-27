package orchestrator

import (
	"testing"
	"time"
)

func TestWaitWorkersReturnsAfterCompletion(t *testing.T) {
	o := &Orchestrator{}
	o.wg.Add(1)
	go func() {
		defer o.wg.Done()
		time.Sleep(10 * time.Millisecond)
	}()
	if !o.waitWorkers(time.Second) {
		t.Fatalf("waitWorkers must wait for the goroutine to finish")
	}
}

func TestWaitWorkersReportsTimeout(t *testing.T) {
	o := &Orchestrator{}
	o.wg.Add(1)
	release := make(chan struct{})
	go func() {
		<-release
		o.wg.Done()
	}()
	if o.waitWorkers(20 * time.Millisecond) {
		t.Fatalf("waitWorkers must return false on timeout")
	}
	close(release)
	o.wg.Wait()
}
