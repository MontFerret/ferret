package probes

import (
	"errors"
	"os"
	"strings"
	"testing"

	"go.starlark.net/starlark"
)

func TestStarlarkIteratorExit(t *testing.T) {
	for _, body := range []string{"break", "fail('body')"} {
		t.Run(body, func(t *testing.T) {
			source := &iterable{label: "source"}
			_, err := starlark.ExecFile(&starlark.Thread{}, "iterator.star",
				"def run():\n    for x in source:\n        "+body+"\nrun()",
				starlark.StringDict{"source": source})

			if body == "break" && err != nil {
				t.Fatal(err)
			}

			if body != "break" && (err == nil || !strings.Contains(err.Error(), "body")) {
				t.Fatalf("expected body failure, got %v", err)
			}

			if source.finished != 1 {
				t.Fatalf("expected one Done, got %d", source.finished)
			}
		})
	}
}

func TestConcurrentFileClose(t *testing.T) {
	f, err := os.Open("go.mod")
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- f.Close()
		}()
	}

	close(start)
	var successes, closed int
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			successes++
		case errors.Is(err, os.ErrClosed):
			closed++
		default:
			t.Fatalf("unexpected close error: %v", err)
		}
	}

	if successes != 1 || closed != 1 {
		t.Fatalf("successes=%d closed=%d", successes, closed)
	}
}
