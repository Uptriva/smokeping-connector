package source

import (
	"bufio"
	"context"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/uptriva/smokeping-connector/internal/config"
	"github.com/uptriva/smokeping-connector/internal/model"
)

type RawlogSource struct {
	cfg config.RawlogSource
}

func NewRawlogSource(cfg config.RawlogSource) *RawlogSource {
	return &RawlogSource{cfg: cfg}
}

func (s *RawlogSource) Name() string { return "rawlog" }

func parseRawlogLine(line string, source string) (*model.Sample, bool) {
	f := strings.Fields(line)
	if len(f) < 4 {
		return nil, false
	}
	ts, err := strconv.ParseInt(f[0], 10, 64)
	if err != nil {
		return nil, false
	}
	lossStr := strings.TrimSuffix(f[2], "%")
	loss, err := strconv.ParseFloat(lossStr, 64)
	if err != nil {
		return nil, false
	}
	median, err := strconv.ParseFloat(f[3], 64)
	if err != nil {
		return nil, false
	}
	var pings []float64
	for _, p := range f[4:] {
		if len(pings) >= 1000 {
			break
		}
		v, err := strconv.ParseFloat(p, 64)
		if err != nil {
			break
		}
		pings = append(pings, v)
	}
	s := &model.Sample{
		Timestamp: time.Unix(ts, 0).UTC(),
		Probe:     "smokeping",
		Source:    source,
		Target:    f[1],
	}
	s.Metrics.LossPct = loss
	s.Metrics.MedianMs = median
	s.Metrics.PingsMs = pings
	if len(pings) > 0 {
		mn, mx := pings[0], pings[0]
		for _, p := range pings {
			if p < mn {
				mn = p
			}
			if p > mx {
				mx = p
			}
		}
		s.Metrics.MinMs = &mn
		s.Metrics.MaxMs = &mx
	}
	return s, true
}

func (s *RawlogSource) Start(ctx context.Context, out chan<- model.Sample) error {
	if s.cfg.Path == "" {
		return nil
	}
	go func() {
		var offset int64
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			f, err := os.Open(s.cfg.Path)
			if err != nil {
				time.Sleep(5 * time.Second)
				continue
			}
			st, err := f.Stat()
			if err != nil || st.Size() < offset {
				offset = 0
			}
			if _, err := f.Seek(offset, 0); err != nil {
				offset = 0
				f.Close()
				time.Sleep(2 * time.Second)
				continue
			}
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if line == "" {
					continue
				}
				sample, ok := parseRawlogLine(line, s.cfg.Source)
				if !ok {
					continue
				}
				select {
				case out <- *sample:
				case <-ctx.Done():
					f.Close()
					return
				}
			}
			if err := sc.Err(); err != nil {
				log.Printf("rawlog source: read error: %v", err)
			}
			pos, _ := f.Seek(0, 1)
			offset = pos
			f.Close()
			time.Sleep(2 * time.Second)
		}
	}()
	log.Printf("rawlog source tailing %s", s.cfg.Path)
	return nil
}
