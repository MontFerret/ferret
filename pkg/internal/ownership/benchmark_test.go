package ownership_test

import (
	"errors"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

var createdHandle *runtime.Acquisition

func releaseNothing() error { return nil }

func BenchmarkOwnership(b *testing.B) {
	b.Run("EmptyLedger", func(b *testing.B) {
		var owner ownership.Owner
		for b.Loop() {
			if err := owner.Drain(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("EmptyAccount", func(b *testing.B) {
		for b.Loop() {
			o, err := ownership.NewExecution(1)
			if err != nil {
				b.Fatal(err)
			}
			if err := o.Drain(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Creation", func(b *testing.B) {
		for b.Loop() {
			createdHandle = runtime.NewAcquisition(releaseNothing)
		}
	})
	b.Run("Duplicate", func(b *testing.B) {
		o := execution(b, 1)
		p := o.Permit()
		h := runtime.NewAcquisition(releaseNothing)
		check(b, p.Adopt(h), nil)
		for b.Loop() {
			if err := p.Adopt(h); err != nil {
				b.Fatal(err)
			}
		}
		check(b, o.Drain(), nil)
	})
	b.Run("Rejected", func(b *testing.B) {
		o := execution(b, 1)
		p := o.Permit()
		h := runtime.NewAcquisition(releaseNothing)
		ticket := reserve(b, p)
		for b.Loop() {
			if err := p.Adopt(h); err != ownership.ErrLimit {
				b.Fatal(err)
			}
		}
		check(b, ticket.Cancel(), nil)
		check(b, h.Close(), nil)
	})
	b.Run("ReserveCancel", func(b *testing.B) {
		o := execution(b, 1)
		p := o.Permit()
		for b.Loop() {
			r, err := p.Reserve()
			if err != nil {
				b.Fatal(err)
			}
			if err := r.Cancel(); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, operation := range []string{"Adopt", "ReservedCommit", "CommitAcquisition", "Settle", "Handoff", "Drain32"} {
		b.Run(operation, func(b *testing.B) { benchmarkPrepared(b, operation) })
	}
	b.Run("ContendedReserveCancel", func(b *testing.B) {
		o := execution(b, 1)
		p := o.Permit()
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				r, err := p.Reserve()
				if errors.Is(err, ownership.ErrLimit) {
					continue
				}
				if err != nil {
					b.Error(err)
				} else if err := r.Cancel(); err != nil {
					b.Error(err)
				}
			}
		})
	})
	b.Run("FixedPeak8", func(b *testing.B) {
		o := execution(b, 8)
		p := o.Permit()
		var live [8]*runtime.Acquisition
		for b.Loop() {
			for i := range live {
				live[i] = runtime.NewAcquisition(releaseNothing)
				if err := p.Adopt(live[i]); err != nil {
					b.Fatal(err)
				}
			}
			for _, h := range live {
				if err := o.Settle(h); err != nil {
					b.Fatal(err)
				}
			}
		}
	})
}

// Prepare independent owners in batches so timing and allocation counts
// cover only the named transition. Drain32 reports one complete 32-entry drain.
func benchmarkPrepared(b *testing.B, operation string) {
	type fixture struct {
		owner  ownership.Owner
		permit ownership.Permit
		ticket ownership.Reservation
		handle *runtime.Acquisition
	}
	const batch = 128
	b.StopTimer()
	for completed := 0; completed < b.N; {
		fixtures := make([]fixture, min(batch, b.N-completed))
		for i := range fixtures {
			f := &fixtures[i]
			f.owner = execution(b, 32)
			f.permit = f.owner.Permit()
			f.handle = runtime.NewAcquisition(releaseNothing)
			switch operation {
			case "ReservedCommit", "CommitAcquisition":
				f.ticket = reserve(b, f.permit)
				check(b, f.ticket.Start(), nil)
			case "Settle", "Handoff", "Drain32":
				check(b, f.permit.Adopt(f.handle), nil)
				if operation == "Drain32" {
					for range 31 {
						check(b, f.permit.Adopt(runtime.NewAcquisition(releaseNothing)), nil)
					}
				}
			}
		}
		b.StartTimer()
		for i := range fixtures {
			f := &fixtures[i]
			var err error
			switch operation {
			case "Adopt":
				err = f.permit.Adopt(f.handle)
			case "ReservedCommit":
				err = f.ticket.Commit(f.handle)
			case "CommitAcquisition":
				err = f.ticket.CommitAcquisition(*f.handle)
			case "Settle":
				err = f.owner.Settle(f.handle)
			case "Handoff":
				f.owner, err = f.owner.Handoff()
			case "Drain32":
				err = f.owner.Drain()
			}
			if err != nil {
				b.Fatal(err)
			}
		}
		b.StopTimer()
		for _, f := range fixtures {
			check(b, f.owner.Drain(), nil)
		}
		completed += len(fixtures)
	}
}
