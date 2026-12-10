package vm

import (
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	"github.com/MontFerret/ferret/v2/pkg/internal/cleanup"
	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
)

// Pool represents a pool of reusable virtual machines for executing bytecode programs with configurable options.
// It allows for efficient management of resources by reusing VM instances, reducing the overhead of creating new VMs for each execution.
type Pool struct {
	closeDone chan struct{}
	program   *bytecode.Program
	inUse     map[*VM]struct{}
	opts      []Option
	idle      []*VM
	total     int
	max       int
	maxTotal  int
	mu        sync.Mutex
	closed    bool
}

func NewPool(program *bytecode.Program, max int, opts ...Option) *Pool {
	return NewPoolWithLimits(program, max, 0, opts...)
}

func NewPoolWithLimits(program *bytecode.Program, maxIdle, maxTotal int, opts ...Option) *Pool {
	if maxIdle < 0 {
		maxIdle = 0
	}

	if maxTotal < 0 {
		maxTotal = 0
	}

	return &Pool{
		program:  program,
		opts:     opts,
		inUse:    make(map[*VM]struct{}),
		max:      maxIdle,
		maxTotal: maxTotal,
	}
}

func (p *Pool) Acquire() (*VM, error) {
	p.mu.Lock()
	if p.inUse == nil {
		p.inUse = make(map[*VM]struct{})
	}

	if p.closed {
		p.mu.Unlock()

		return nil, ErrPoolClosed
	}

	if len(p.idle) > 0 {
		vm := p.idle[len(p.idle)-1]
		p.idle = p.idle[:len(p.idle)-1]
		p.inUse[vm] = struct{}{}
		p.mu.Unlock()

		return vm, nil
	}

	if p.maxTotal > 0 && p.total >= p.maxTotal {
		p.mu.Unlock()

		return nil, ErrPoolExhausted
	}

	program := p.program
	opts := p.opts
	p.total++
	p.mu.Unlock()

	// The reservation is returned on every exit that does not hand out an
	// instance, including an option that panics while the VM is built.
	reserved := true
	defer func() {
		if reserved {
			p.unreserve()
		}
	}()

	instance, err := NewWith(program, opts...)
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()

		return nil, joinCleanup(ErrPoolClosed, ownership.AttemptRelease(instance.Close))
	}

	reserved = false

	p.inUse[instance] = struct{}{}
	p.mu.Unlock()

	return instance, nil
}

func (p *Pool) unreserve() {
	p.mu.Lock()
	if p.total > 0 {
		p.total--
	}
	p.mu.Unlock()
}

// Release returns vm to the pool, or disposes of it when the pool is closed or
// its idle capacity is full. The capacity vm held is returned before the
// disposal runs, so a failed disposal cannot strand it. Release has no error
// result: a disposal failure, including a panic, goes to the VM's cleanup
// reporter.
func (p *Pool) Release(vm *VM) {
	if vm == nil {
		return
	}

	shouldClose := false

	p.mu.Lock()
	if _, ok := p.inUse[vm]; !ok {
		p.mu.Unlock()

		return
	}

	delete(p.inUse, vm)

	switch {
	case p.closed || vm.closed:
		shouldClose = !vm.closed

		if p.total > 0 {
			p.total--
		}
	case p.max == 0 || len(p.idle) >= p.max:
		// Idle retention is capped separately from total live capacity.
		shouldClose = true

		if p.total > 0 {
			p.total--
		}
	default:
		p.idle = append(p.idle, vm)
	}

	p.mu.Unlock()

	if shouldClose {
		// Close clears the VM's configuration, so the route is read first.
		reporter := vm.config.cleanupErrorReporter
		cleanup.Report(reporter, ownership.AttemptRelease(vm.Close))
	}
}

// Close disposes of every idle VM and rejects further acquisitions. Each idle
// VM gets one isolated attempt and the failures are returned joined. Instances
// still in use are disposed of when they are released. Closing again returns
// nil after idle disposal completes. Cleanup callbacks must not wait on Close.
func (p *Pool) Close() error {
	p.mu.Lock()
	if p.closed {
		done := p.closeDone
		p.mu.Unlock()
		if done != nil {
			<-done
		}
		return nil
	}
	p.closed = true
	idle := p.idle
	p.idle = nil
	p.program = nil
	p.opts = nil

	if len(idle) > 0 {
		p.closeDone = make(chan struct{})
		defer close(p.closeDone)
		if p.total >= len(idle) {
			p.total -= len(idle)
		} else {
			p.total = 0
		}
	}

	p.mu.Unlock()

	var err error
	for _, vm := range idle {
		err = joinCleanup(err, ownership.AttemptRelease(vm.Close))
	}

	return err
}
