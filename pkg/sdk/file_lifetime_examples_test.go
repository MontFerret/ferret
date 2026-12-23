package sdk_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/sdk"
	"github.com/MontFerret/ferret/v2/pkg/sdk/sdktest"
)

func TestFileLifetimes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(path, []byte("ABC"), 0600); err != nil {
		t.Fatal(err)
	}

	external, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer external.Close()

	// Only the byte leaves the private operation. Use its inner context.
	private := sdk.Bind0(func(ctx context.Context) (runtime.Int, error) {
		var value runtime.Int
		err := sdk.WithPrivate(ctx, func(inner context.Context) error {
			view, err := openFile(inner, path)
			if err != nil {
				return err
			}

			value, err = firstByte(view.Target())

			return err
		})

		return value, err
	})

	// The view escapes. Publish before returning it or calling a setter.
	publish := sdk.Bind0(func(ctx context.Context) (*sdk.HostValue[*os.File], error) {
		return openFile(ctx, path)
	})

	// The caller lends an existing file and remains responsible for it.
	borrow := sdk.Bind0(func(context.Context) (runtime.Int, error) {
		return firstByte(external)
	})

	scope := sdktest.NewManagedScope(t, 1)
	if value, err := scope.Invoke(t.Context(), private); err != nil || value != runtime.Int(65) {
		t.Fatalf("private read: %v, %v", value, err)
	}

	result, err := scope.Invoke(t.Context(), publish)
	if err != nil {
		t.Fatal(err)
	}

	published := result.(*sdk.HostValue[*os.File]).Target()
	if value, err := firstByte(published); err != nil || value != 65 {
		t.Fatalf("published read: %d, %v", value, err)
	}

	if _, err := scope.Invoke(t.Context(), private); !errors.Is(err, sdk.ErrResourceLimit) {
		t.Fatalf("private open at capacity: %v", err)
	}

	if value, err := scope.Invoke(t.Context(), borrow); err != nil || value != runtime.Int(65) {
		t.Fatalf("borrowed read at capacity: %v, %v", value, err)
	}

	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := firstByte(published); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("published read after disposal: %v", err)
	}

	if value, err := firstByte(external); err != nil || value != 65 {
		t.Fatalf("lender read after disposal: %d, %v", value, err)
	}
}

func firstByte(file *os.File) (runtime.Int, error) {
	var b [1]byte
	_, err := file.ReadAt(b[:], 0)

	return runtime.Int(b[0]), err
}
