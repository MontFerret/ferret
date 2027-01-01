package data_test

import (
	"context"
	"errors"
	"io"
	"math"
	"strconv"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/internal/jsonview"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
	"github.com/MontFerret/ferret/v2/pkg/vm/internal/data"
)

type (
	// keyLeaf bounds key formatting that is not stopped by the codec.
	keyLeaf struct {
		runtime.Value
		onCall func()
		calls  int
	}

	// iterationLimitedKey yields itself until its iterations are spent.
	iterationLimitedKey struct {
		runtime.Value
		failure   error
		remaining int
	}

	singleValueIterator struct {
		value runtime.Value
	}

	// keyedMap supplies an arbitrary key, which native objects cannot hold.
	keyedMap struct {
		*runtime.Object
		key       runtime.Value
		failure   error
		remaining int
	}

	// stoppingOperation fails once its steps are spent.
	stoppingOperation struct {
		jsonview.Operation
		failure   error
		remaining int
	}
)

func (l *keyLeaf) String() string {
	l.calls++
	if l.calls > 2048 {
		panic("leaf budget exhausted")
	}

	if l.onCall != nil {
		l.onCall()
	}

	return "leaf"
}

func (k *iterationLimitedKey) String() string {
	return "key"
}

func (k *iterationLimitedKey) Iterate(context.Context) (runtime.Iterator, error) {
	if k.remaining == 0 {
		return nil, k.failure
	}

	k.remaining--

	return &singleValueIterator{value: k}, nil
}

func (it *singleValueIterator) Next(context.Context) (runtime.Value, runtime.Value, error) {
	value := it.value
	if value == nil {
		return runtime.None, runtime.None, io.EOF
	}

	it.value = nil

	return value, runtime.Int(0), nil
}

func (m *keyedMap) ForEach(ctx context.Context, predicate runtime.KeyReadablePredicate) error {
	if m.remaining == 0 {
		return m.failure
	}

	m.remaining--
	_, err := predicate(ctx, runtime.Int(1), m.key)

	return err
}

func (op *stoppingOperation) Step() error {
	if op.remaining == 0 {
		return op.failure
	}

	op.remaining--

	return nil
}

func (op *stoppingOperation) Stopped(err error) bool {
	return errors.Is(err, op.failure)
}

func newLimitedCodec(t *testing.T, limit int) json.Codec {
	t.Helper()

	codec, err := json.New(json.WithMaxDepth(limit))
	if err != nil {
		t.Fatal(err)
	}

	return codec
}

func newGroupedCollector(t *testing.T, keys ...runtime.Value) data.Transformer {
	t.Helper()

	plan := bytecode.NewAggregatePlan([]runtime.String{"n"}, []bytecode.AggregateKind{bytecode.AggregateCount}, false)
	collector := data.NewGroupedAggregateCollector(plan)

	for _, key := range keys {
		if err := collector.Set(t.Context(), key, runtime.None); err != nil {
			t.Fatal(err)
		}
	}

	return collector
}

func TestAggregateCollectorJSONTracksItsOwnIdentity(t *testing.T) {
	collector := data.NewAggregateCollector(bytecode.NewAggregatePlan(nil, nil, false))
	if err := collector.Set(t.Context(), runtime.String("group"), runtime.None); err != nil {
		t.Fatal(err)
	}

	// The collector and its group count as one level each.
	out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 2), collector)
	if err != nil || string(out) != `{"group":[null]}` {
		t.Fatalf("encode at the limit = %s, %v", out, err)
	}

	if _, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 1), collector); !errors.Is(err, json.ErrMaxDepthExceeded) {
		t.Fatalf("encode beyond the limit returned %v", err)
	}

	if err := collector.Set(t.Context(), runtime.String("group"), collector); err != nil {
		t.Fatal(err)
	}

	if _, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 2), collector); !errors.Is(err, json.ErrCyclicValue) {
		t.Fatalf("collector containing itself returned %v", err)
	}
}

func TestGroupedCollectorJSONStopsCyclicKeys(t *testing.T) {
	failure := errors.New("iteration budget exhausted")
	host := &iterationLimitedKey{Value: runtime.None, failure: failure, remaining: 64}

	native := runtime.NewArrayWith(&keyLeaf{Value: runtime.None})
	_ = native.Append(t.Context(), native)

	for name, key := range map[string]runtime.Value{"host": host, "native": native} {
		for _, limit := range []int{1, json.DefaultMaxDepth} {
			t.Run(name, func(t *testing.T) {
				defer func() {
					if cause := recover(); cause != nil {
						t.Fatalf("key formatting was not bounded: %v", cause)
					}
				}()

				_, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, limit), newGroupedCollector(t, key))
				if !errors.Is(err, json.ErrCyclicValue) {
					t.Fatalf("limit %d with %d iterations left: %v", limit, host.remaining, err)
				}
			})
		}
	}
}

func TestGroupedCollectorJSONKeyFormattingObservesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	leaf := &keyLeaf{Value: runtime.None, onCall: cancel}

	leaves := make([]runtime.Value, 1024)
	for i := range leaves {
		leaves[i] = leaf
	}

	_, err := ferretencoding.EncodeBytes(ctx, json.Default, newGroupedCollector(t, runtime.NewArrayOf(leaves)))
	if !errors.Is(err, context.Canceled) || leaf.calls > 256 {
		t.Fatalf("canceled key returned %v after %d calls", err, leaf.calls)
	}
}

func TestGroupedCollectorJSONKeepsKeyText(t *testing.T) {
	failing := &iterationLimitedKey{Value: runtime.None, failure: errors.New("iteration failed")}
	nested := runtime.NewArrayWith(runtime.Int(1), runtime.NewObjectWith(map[string]runtime.Value{"a": runtime.String("<")}))

	// A key that cannot be iterated falls back to its own text.
	for want, key := range map[string]runtime.Value{
		`{"text::0":0}`:        runtime.String("text"),
		`{"0:1;1:a:<;;::0":0}`: nested,
		`{"key::0":0}`:         failing,
		`{"a:0:true;;::0":0}`:  newBoxedObject("a", runtime.NewArrayWith(runtime.True)),
		`{"1::0":0}`:           runtime.Int(1),
		`{"::0":0}`:            runtime.NewArray(0),
		`{"Box[int](1)::0":0}`: runtime.NewBox(1),
		`{"0:0:0:;;;::0":0}`:   runtime.NewArrayWith(runtime.NewArrayWith(runtime.NewArrayWith(runtime.None))),
	} {
		// The enclosing array leaves one level for the collector itself.
		out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 2), runtime.NewArrayWith(newGroupedCollector(t, key)))
		if err != nil || string(out) != "["+want+"]" {
			t.Fatalf("encode = %s, %v; want %s", out, err, want)
		}
	}
}

func TestVMValueJSONStopsCycleThroughMapKey(t *testing.T) {
	failure := errors.New("visit budget exhausted")
	object := newBoxedObject()
	key := runtime.NewArrayWith(object)
	// Every nested key escapes the text of the next one, which doubles its size.
	host := &keyedMap{Object: runtime.NewObject(), key: key, failure: failure, remaining: 8}
	object.SetStringCached("host", host)

	if _, err := ferretencoding.EncodeBytes(t.Context(), json.Default, object); !errors.Is(err, json.ErrCyclicValue) {
		t.Fatalf("cycle through a key with %d visits left: %v", host.remaining, err)
	}
}

func TestVMValueJSONKeepsMapKeyText(t *testing.T) {
	collector := data.NewAggregateCollector(bytecode.NewAggregatePlan(nil, nil, false))
	if err := collector.Set(t.Context(), runtime.String("group"), runtime.Int(1)); err != nil {
		t.Fatal(err)
	}

	object := newBoxedObject("b", runtime.String("<&>"), "a", newBoxedObject())
	// A value that cannot be encoded keeps its fallback text.
	invalid := newBoxedObject("x", runtime.Float(math.NaN()))

	for _, key := range []runtime.Value{
		object, collector, invalid, newGroupedCollector(t, runtime.String("k")),
		runtime.NewArrayWith(object, object, invalid, collector, runtime.NewBox(object)),
	} {
		want, err := ferretencoding.EncodeBytes(t.Context(), json.Default, runtime.String(key.String()))
		if err != nil {
			t.Fatal(err)
		}

		out, err := ferretencoding.EncodeBytes(t.Context(), newLimitedCodec(t, 1), &keyedMap{Object: runtime.NewObject(), key: key, remaining: 1})
		if err != nil || string(out) != "{"+string(want)+":1}" {
			t.Fatalf("key text = %s, %v; want %s", out, err, want)
		}
	}
}

func TestCollectorJSONViewSamplesCancellation(t *testing.T) {
	keys := make([]runtime.String, 8)
	kinds := make([]bytecode.AggregateKind, len(keys))
	for i := range keys {
		keys[i] = runtime.String(strconv.Itoa(i))
	}

	planned := data.NewAggregateCollector(bytecode.NewAggregatePlan(keys, kinds, false))
	if err := planned.Set(t.Context(), keys[0], runtime.Int(1)); err != nil {
		t.Fatal(err)
	}

	grouped := data.NewAggregateCollector(bytecode.NewAggregatePlan(nil, nil, false))
	for _, key := range keys {
		if err := grouped.Set(t.Context(), key, runtime.Int(1)); err != nil {
			t.Fatal(err)
		}
	}

	for name, collector := range map[string]data.Transformer{
		"planned keys": planned, "groups": grouped, "group entries": newGroupedCollector(t, runtime.Int(1), runtime.Int(2), runtime.Int(3)),
	} {
		t.Run(name, func(t *testing.T) {
			op := &stoppingOperation{failure: context.Canceled, remaining: 3}

			if _, err := collector.(jsonview.Viewer).JSONView(t.Context(), op); !errors.Is(err, op.failure) {
				t.Fatalf("projection ignored its checkpoint: %v", err)
			}
		})
	}
}
