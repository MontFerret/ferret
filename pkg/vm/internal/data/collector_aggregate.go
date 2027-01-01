package data

import (
	"context"
	"errors"
	"io"
	"sort"

	"github.com/MontFerret/ferret/v2/pkg/bytecode"
	ferretencoding "github.com/MontFerret/ferret/v2/pkg/encoding"
	"github.com/MontFerret/ferret/v2/pkg/encoding/json"
	"github.com/MontFerret/ferret/v2/pkg/internal/jsonview"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type AggregateCollector struct {
	singleGroupValue runtime.List
	// marshal is set only for a JSON stand-in.
	marshal        func() ([]byte, error)
	groups         map[string]runtime.List
	singleGroupKey string
	states         []aggregateState
	plan           bytecode.AggregatePlan
	hasSingleGroup bool
	hasData        bool
}

func NewAggregateCollector(plan bytecode.AggregatePlan) Transformer {
	return &AggregateCollector{
		plan:   plan,
		states: make([]aggregateState, len(plan.Keys)),
	}
}

func (c *AggregateCollector) Iterate(ctx context.Context) (runtime.Iterator, error) {
	if !c.hasData {
		return &aggregateIterator{}, nil
	}

	iter := &aggregateIterator{
		collector: c,
	}

	if len(c.groups) > 0 {
		iter.groupKeys = make([]string, 0, len(c.groups))

		for key := range c.groups {
			iter.groupKeys = append(iter.groupKeys, key)
		}

		sort.Strings(iter.groupKeys)
	}

	return iter, nil
}

func (c *AggregateCollector) Set(ctx context.Context, key, value runtime.Value) error {
	keyStr, err := normalizeCollectorKey(ctx, key)
	if err != nil {
		return err
	}

	if idx, ok := c.plan.Index[keyStr]; ok {
		c.hasData = true
		c.update(idx, value)

		return nil
	}

	c.hasData = true

	// Fast path: first non-aggregate key is stored in the single-group slot.
	if !c.hasSingleGroup && len(c.groups) == 0 {
		c.singleGroupKey = keyStr
		c.singleGroupValue = runtime.NewArray(4)
		c.hasSingleGroup = true

		return c.singleGroupValue.Append(ctx, value)
	}

	// If a second distinct key appears, promote to the groups map.
	if c.hasSingleGroup {
		if keyStr == c.singleGroupKey {
			return c.singleGroupValue.Append(ctx, value)
		}

		c.groups = promoteSingleGroup(c.groups, c.singleGroupKey, c.singleGroupValue)

		c.hasSingleGroup = false
		c.singleGroupKey = ""
		c.singleGroupValue = nil
	}

	if c.groups == nil {
		c.groups = make(map[string]runtime.List)
	}

	group, exists := c.groups[keyStr]
	if !exists {
		group = runtime.NewArray(4)
		c.groups[keyStr] = group
	}

	return group.Append(ctx, value)
}

func (c *AggregateCollector) UpdateAggregate(idx int, value runtime.Value) error {
	if err := validateAggregateSelectorIndex(idx, len(c.plan.Keys)); err != nil {
		return err
	}

	c.hasData = true
	c.update(idx, value)

	return nil
}

func (c *AggregateCollector) Get(ctx context.Context, key runtime.Value) (runtime.Value, error) {
	keyStr, err := normalizeCollectorKey(ctx, key)
	if err != nil {
		return nil, err
	}

	if idx, ok := c.plan.Index[keyStr]; ok {
		return c.valueFor(idx), nil
	}

	if c.hasSingleGroup && keyStr == c.singleGroupKey {
		return c.singleGroupValue, nil
	}

	if group, ok := c.groups[keyStr]; ok {
		return group, nil
	}

	return runtime.None, collectorKeyNotFound(keyStr)
}

func (c *AggregateCollector) Length(_ context.Context) (runtime.Int, error) {
	if !c.hasData {
		return 0, nil
	}

	groupCount := len(c.groups)

	if c.hasSingleGroup {
		groupCount++
	}

	return runtime.Int(len(c.plan.Keys) + groupCount), nil
}

func (c *AggregateCollector) MarshalJSON() ([]byte, error) {
	if c != nil && c.marshal != nil {
		return c.marshal()
	}

	return ferretencoding.EncodeBytes(context.Background(), json.Default, c)
}

func (c *AggregateCollector) JSONView(ctx context.Context, op jsonview.Operation) (runtime.Map, error) {
	obj := runtime.NewObject()

	if c.hasData {
		for i, key := range c.plan.Keys {
			if err := op.Step(); err != nil {
				return nil, err
			}

			_ = obj.Set(ctx, key, c.valueFor(i))
		}

		if c.hasSingleGroup {
			_ = obj.Set(ctx, runtime.NewString(c.singleGroupKey), c.singleGroupValue)
		}

		for key, value := range c.groups {
			if err := op.Step(); err != nil {
				return nil, err
			}

			_ = obj.Set(ctx, runtime.NewString(key), value)
		}
	}

	return obj, nil
}

func (c *AggregateCollector) JSONStandIn(marshal func() ([]byte, error)) runtime.Value {
	return &AggregateCollector{marshal: marshal}
}

func (c *AggregateCollector) String() string {
	encoded, err := c.MarshalJSON()

	if err != nil {
		return "[AggregateCollector]"
	}

	return string(encoded)
}

func (c *AggregateCollector) Hash() uint64 {
	return 0
}

func (c *AggregateCollector) Copy() runtime.Value {
	return c
}

func (c *AggregateCollector) Close() error {
	var err error
	if c.hasSingleGroup {
		if closer, ok := c.singleGroupValue.(io.Closer); ok {
			err = closer.Close()
		}
	} else {
		errs := make([]error, 0, len(c.groups))
		for _, group := range c.groups {
			if closer, ok := group.(io.Closer); ok {
				if closeErr := closer.Close(); closeErr != nil {
					errs = append(errs, closeErr)
				}
			}
		}

		err = errors.Join(errs...)
	}

	c.states = nil
	c.hasSingleGroup = false
	c.singleGroupKey = ""
	c.singleGroupValue = nil
	c.groups = nil
	c.hasData = false

	return err
}

func (c *AggregateCollector) update(idx int, value runtime.Value) {
	state := &c.states[idx]
	updateAggregateState(state, c.plan.Kinds[idx], value)
}

func (c *AggregateCollector) valueFor(idx int) runtime.Value {
	return aggregateValueFor(c.states[idx], c.plan.Kinds[idx])
}
