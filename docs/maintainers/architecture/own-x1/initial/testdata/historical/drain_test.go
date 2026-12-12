package ownx1_test

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestBatch(t *testing.T) {
	s := &source{}
	b := &batch{}
	l, _ := s.acquire()
	if b.add(l) != nil || b.add(l) == nil {
		t.Fatal("duplicate")
	}

	order := ""
	first := errors.New("first")
	second := errors.New("second")
	b.pending = append(b.pending,
		closeFunc(func() error { order += "a"; return first }),
		closeFunc(func() error { order += "b"; panic("bad") }),
		closeFunc(func() error { order += "c"; return errors.Join(b.Close(), second) }))
	err := b.Close()
	if order != "cba" || !errors.Is(err, first) || !errors.Is(err, second) || b.Close() != nil || s.attempts != 1 || s.open != 0 {
		t.Fatalf("%s err=%v state=%+v", order, err, s)
	}

	late, _ := s.acquire()
	if b.add(late) == nil {
		t.Fatal("stale registration")
	}

	_ = late.Close()
}

func TestExternal(t *testing.T) {
	left, right := net.Pipe()
	defer right.Close()

	f, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}

	b := &batch{pending: []io.Closer{left, f}}
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := f.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}

	_ = right.SetReadDeadline(time.Now().Add(time.Second))

	if _, err := right.Read(make([]byte, 1)); err != io.EOF {
		t.Fatal(err)
	}
}

func TestCleanupLatency(t *testing.T) {
	for _, delay := range []time.Duration{0, time.Millisecond} {
		var samples []int64

		for range 101 {
			s := &source{}
			b := &batch{}

			for range 1024 {
				l, _ := s.acquire()
				_ = b.add(l)
			}

			if delay != 0 {
				b.pending = append(b.pending, closeFunc(func() error { time.Sleep(delay); return nil }))
			}

			start := time.Now()
			err := b.Close()
			samples = append(samples, time.Since(start).Nanoseconds())
			if err != nil || s.open != 0 || s.attempts != 1024 {
				t.Fatal(err, s)
			}
		}

		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		t.Logf("delay=%v ns p50=%d p95=%d p99=%d all=%v", delay, samples[50], samples[95], samples[99], samples)
	}
}
