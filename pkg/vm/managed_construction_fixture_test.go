package vm

import (
	"context"
	"os"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	fileDestination struct {
		runtime.List
		file *os.File
	}

	overlapList struct {
		runtime.List
		grant        runtime.DestinationGrant[runtime.List]
		declarations int
	}

	hookedDestination struct {
		runtime.List
		write func(context.Context) error
	}

	failedMergeSource struct {
		runtime.Map
		err error
	}
)

func (l *fileDestination) Append(ctx context.Context, value runtime.Value) error {
	if _, err := l.file.Write([]byte{byte(value.(runtime.Int))}); err != nil {
		return err
	}

	return l.List.Append(ctx, value)
}

func (l *fileDestination) At(_ context.Context, index runtime.Int) (runtime.Value, error) {
	var b [1]byte
	if _, err := l.file.ReadAt(b[:], int64(index)); err != nil {
		return nil, err
	}

	return runtime.Int(b[0]), nil
}

func (l *overlapList) Copy() runtime.Value { return l }

func (l *overlapList) Destination(context.Context) (runtime.DestinationGrant[runtime.List], error) {
	l.declarations++

	return l.grant, nil
}

func (l *hookedDestination) Append(ctx context.Context, value runtime.Value) error {
	if err := l.write(ctx); err != nil {
		return err
	}

	return l.List.Append(ctx, value)
}

func (s *failedMergeSource) Copy() runtime.Value { return s }

func (s *failedMergeSource) ForEach(context.Context, runtime.KeyReadablePredicate) error {
	return s.err
}
