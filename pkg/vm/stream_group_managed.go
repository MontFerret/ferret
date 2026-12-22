package vm

import (
	"context"
	"errors"
	"sync"

	"github.com/MontFerret/ferret/v2/pkg/internal/ownership"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type managedStreamArm struct {
	work    error
	payload any
	scope   ownership.StreamGroupScope
	aborted bool
}

// Each arm resolves and subscribes independently under the same execution
// permit. Admission serializes only the actual reservation and transfer.
// Never infer transfer order from a provider returning or a worker exiting.
func openStreamGroup(ctx context.Context, permit ownership.Permit, descriptors []streamGroupDescriptor) (*data.StreamGroupValue, error) {
	setup, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	order := make([]int, 0, len(descriptors))
	opened := make([]runtime.OpenedStream, len(descriptors))
	arms := make([]managedStreamArm, len(descriptors))

	var workers sync.WaitGroup
	for i := range descriptors {
		if setup.Err() != nil {
			break
		}

		arm := &arms[i]
		arm.scope = ownership.StreamGroupScope{
			StreamScope: ownership.StreamScope{CursorScope: ownership.CursorScope{Context: ctx, Permit: permit}},
			Order:       &order,
			Index:       i,
		}

		d, result := &descriptors[i], &opened[i]

		// The VM can open the last arm while its peers are setting up.
		// Every arm uses the same checks, recovery and cancellation.
		if i == len(descriptors)-1 {
			openStreamArm(setup, cancel, d, arm, result)
		} else {
			workers.Go(func() { openStreamArm(setup, cancel, d, arm, result) })
		}
	}

	workers.Wait()
	group := data.NewManagedStreamGroup(opened, order)
	if setup.Err() == nil {
		return group, nil
	}

	// Preserve declaration order for independent setup failures and panics.
	// Only the work channel can contain fail-fast cancellation. A release
	// returning the very same sentinel is a real, independent occurrence.
	var cleanup error
	var payload any
	for i := range arms {
		if payload == nil {
			payload = arms[i].payload
		}

		cleanup = ownership.Join(cleanup, arms[i].scope.Rollback())
	}

	cleanup = ownership.Join(cleanup, group.Close())
	if payload != nil {
		if cleanup != nil {
			panic(&ownership.CursorPanic{Payload: payload, Cleanup: cleanup})
		}

		panic(payload)
	}

	var work error
	for _, arm := range arms {
		if arm.scope.AdmissionCanceled {
			continue
		}

		if arm.aborted && (errors.Is(arm.work, context.Canceled) || errors.Is(arm.work, errStreamGroupSetupAborted)) {
			arm.work = stripStreamGroupInternalCancellation(arm.work)
		}

		work = ownership.Join(work, arm.work)
	}

	return nil, streamSetupFailure(ctx, work, cleanup)
}

func openStreamArm(setup context.Context, cancel context.CancelCauseFunc, d *streamGroupDescriptor, arm *managedStreamArm, result *runtime.OpenedStream) {
	defer func() {
		arm.payload = recover()
		if arm.work != nil || arm.payload != nil {
			arm.aborted = context.Cause(setup) == errStreamGroupSetupAborted
			cancel(errStreamGroupSetupAborted)
		}
	}()

	if setup.Err() == nil {
		*result, arm.work = runtime.OpenScopedStream(&arm.scope, setup, d.observable, runtime.Subscription{
			EventName: d.eventName,
			Options:   d.options,
		})
	}
}

// Supplement the aggregate once with any missing sentinel or caller cause.
// Keep each provider's returned error and each rollback failure, even when
// several occurrences share the same identity.
func streamSetupFailure(ctx context.Context, work, cleanup error) error {
	if canceled := ctx.Err(); canceled != nil {
		if !errors.Is(work, canceled) {
			work = ownership.Join(work, canceled)
		}

		work = ownership.WithCancellationCause(ctx, work)
	}

	if cleanup != nil {
		return &ownership.CursorFailure{Work: work, Cleanup: cleanup}
	}

	return work
}
