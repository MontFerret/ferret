package optimization

import (
	"math/rand"
	"testing"
)

// TestRegisterPoolHandsOutTheLowestFreeRegister compares the pool with a scan
// from the first register.
func TestRegisterPoolHandsOutTheLowestFreeRegister(t *testing.T) {
	for seed := range 500 {
		r := rand.New(rand.NewSource(int64(seed)))
		pinned := map[int]bool{1 + r.Intn(8): true, 1 + r.Intn(8): true}
		pool := newRegisterPool(pinned)
		inUse := map[int]bool{}

		for step := range 300 {
			if r.Intn(2) == 0 {
				want := 1
				for pinned[want] || inUse[want] {
					want++
				}

				if got := pool.lowest(); got != want {
					t.Fatalf("seed %d step %d: lowest = %d, want %d", seed, step, got, want)
				}

				// A register may be asked for and left unclaimed.
				if r.Intn(4) != 0 {
					pool.claim(want)
					inUse[want] = true
				}

				continue
			}

			reg := 1 + r.Intn(20)
			if inUse[reg] {
				pool.release(reg)
				inUse[reg] = false
			}
		}
	}
}

// TestRegisterPoolReleaseOfRegisterItDidNotHandOut releases a register above
// every one the pool has returned. Queued as freed, it would be handed out
// ahead of the lower registers that are free.
func TestRegisterPoolReleaseOfRegisterItDidNotHandOut(t *testing.T) {
	pool := newRegisterPool(map[int]bool{})

	pool.claim(5)
	pool.release(5)

	if got := pool.lowest(); got != 1 {
		t.Fatalf("lowest = %d, want 1", got)
	}
}

// TestRegisterPoolMatchesScanForAnyClaimAndRelease claims and releases
// arbitrary registers, the reserved register 0 among them, and compares every
// answer with a scan from the first register.
func TestRegisterPoolMatchesScanForAnyClaimAndRelease(t *testing.T) {
	for seed := range 500 {
		r := rand.New(rand.NewSource(int64(seed)))
		pinned := map[int]bool{1 + r.Intn(8): true, 1 + r.Intn(8): true}
		pool := newRegisterPool(pinned)
		inUse := map[int]bool{}

		for step := range 300 {
			reg := r.Intn(21)

			switch r.Intn(3) {
			case 0:
				pool.claim(reg)
				inUse[reg] = true
			case 1:
				pool.release(reg)
				inUse[reg] = false
			default:
				want := 1
				for pinned[want] || inUse[want] {
					want++
				}

				if got := pool.lowest(); got != want {
					t.Fatalf("seed %d step %d: lowest = %d, want %d", seed, step, got, want)
				}
			}
		}
	}
}
