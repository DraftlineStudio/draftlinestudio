package indexing

import (
	"sync"
	"testing"
	"time"
)

func TestAnalysisMemoryGateBoundsConcurrentPayload(t *testing.T) {
	const (
		capacity = 10
		jobs     = 6
		weight   = 6
	)
	gate := newAnalysisMemoryGate(capacity)
	start := make(chan struct{})
	release := make(chan struct{})
	entered := make(chan struct{}, jobs)
	var workers sync.WaitGroup

	for range jobs {
		workers.Add(1)
		go func() {
			defer workers.Done()
			<-start
			charged := gate.acquire(weight)
			entered <- struct{}{}
			<-release
			gate.release(charged)
		}()
	}
	close(start)
	select {
	case <-entered:
	case <-time.After(time.Second):
		close(release)
		workers.Wait()
		t.Fatal("no payload entered the memory gate")
	}
	select {
	case <-entered:
		close(release)
		workers.Wait()
		t.Fatal("memory gate allowed a second payload before the first released")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	workers.Wait()
}
