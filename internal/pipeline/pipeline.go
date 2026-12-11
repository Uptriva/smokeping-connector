package pipeline

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/uptriva/smokeping-connector/internal/model"
)

type Output interface {
	Name() string
	SendBatch(ctx context.Context, samples []model.Sample) error
}

type Pipeline struct {
	in      chan model.Sample
	outputs []Output
	size    int
	flush   time.Duration
}

func New(size int, flush time.Duration, outputs ...Output) *Pipeline {
	return &Pipeline{in: make(chan model.Sample, 4096), outputs: outputs, size: size, flush: flush}
}

func (p *Pipeline) In() chan<- model.Sample { return p.in }

func (p *Pipeline) Run(ctx context.Context) {
	batch := make([]model.Sample, 0, p.size)
	ticker := time.NewTicker(p.flush)
	defer ticker.Stop()

	flush := func(fctx context.Context) {
		if len(batch) == 0 {
			return
		}
		var wg sync.WaitGroup
		for _, o := range p.outputs {
			wg.Add(1)
			go func(o Output) {
				defer wg.Done()
				for attempt := 0; attempt < 3; attempt++ {
					if err := o.SendBatch(fctx, batch); err != nil {
						log.Printf("output %s: send failed (attempt %d): %v", o.Name(), attempt+1, err)
						time.Sleep(time.Duration(attempt+1) * 2 * time.Second)
						continue
					}
					return
				}
				log.Printf("output %s: dropping batch of %d samples after retries", o.Name(), len(batch))
			}(o)
		}
		wg.Wait()
		batch = batch[:0]
	}

	for {
		select {
		case s := <-p.in:
			batch = append(batch, s)
			if len(batch) >= p.size {
				flush(ctx)
			}
		case <-ticker.C:
			flush(ctx)
		case <-ctx.Done():
			for {
				select {
				case s := <-p.in:
					batch = append(batch, s)
				default:
					shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
					flush(shutdownCtx)
					cancel()
					return
				}
			}
		}
	}
}
