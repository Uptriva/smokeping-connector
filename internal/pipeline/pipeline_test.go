package pipeline

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/uptriva/smokeping-connector/internal/model"
)

type fakeOutput struct {
	mu      sync.Mutex
	batches [][]model.Sample
	fail    bool
}

func (f *fakeOutput) Name() string { return "fake" }

func (f *fakeOutput) SendBatch(ctx context.Context, samples []model.Sample) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]model.Sample, len(samples))
	copy(cp, samples)
	f.batches = append(f.batches, cp)
	if f.fail {
		return errFake
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }

var errFake = errString("send failed")

func TestPipelineFlushesOnSize(t *testing.T) {
	out := &fakeOutput{}
	p := New(3, time.Hour, out)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	for i := 0; i < 3; i++ {
		p.In() <- model.Sample{Target: "x"}
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		out.mu.Lock()
		n := len(out.batches)
		out.mu.Unlock()
		if n >= 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no flush after reaching batch size")
}

func TestPipelineFlushesOnTimer(t *testing.T) {
	out := &fakeOutput{}
	p := New(100, 50*time.Millisecond, out)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	p.In() <- model.Sample{Target: "x"}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		out.mu.Lock()
		n := len(out.batches)
		out.mu.Unlock()
		if n >= 1 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no flush after flush interval")
}

func TestPipelineRetryThenDrop(t *testing.T) {
	out := &fakeOutput{fail: true}
	p := New(2, time.Hour, out)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	p.In() <- model.Sample{Target: "x"}
	p.In() <- model.Sample{Target: "x"}
	time.Sleep(8 * time.Second)
	out.mu.Lock()
	attempts := len(out.batches)
	out.mu.Unlock()
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3 retries", attempts)
	}
}
