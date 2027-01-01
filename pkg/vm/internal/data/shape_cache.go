package data

import (
	"maps"
	"slices"
)

type (
	ShapeCache struct {
		transitions map[shapeKey]*fastShape
		root        *fastShape
		// marshal is set only for the cache of a JSON stand-in. Keeping it here
		// leaves the size of every other object unchanged.
		marshal       func() ([]byte, error)
		limit         int
		dictThreshold int
		nextID        uint64
	}

	fastShape struct {
		fields map[string]int
		names  []string
		id     uint64
	}

	shapeKey struct {
		key     string
		shapeID uint64
	}
)

type Shape = fastShape

func NewShapeCache(limit, dictThreshold int) *ShapeCache {
	if limit < 0 {
		limit = 0
	}

	cache := &ShapeCache{
		limit:         limit,
		dictThreshold: max(dictThreshold, 0),
		transitions:   make(map[shapeKey]*fastShape),
	}
	cache.root = cache.newShape(nil, nil)

	return cache
}

func (c *ShapeCache) Root() *Shape {
	if c == nil {
		return nil
	}

	return c.root
}

func (c *ShapeCache) Transition(shape *Shape, key string) *Shape {
	if c == nil || shape == nil {
		return nil
	}

	if c.limit > 0 {
		k := shapeKey{shapeID: shape.id, key: key}
		if next, ok := c.transitions[k]; ok {
			return next
		}

		if len(c.transitions) >= c.limit {
			// Hard cap: stop caching new transitions.
			return c.newShapeFrom(shape, key)
		}

		next := c.newShapeFrom(shape, key)
		c.transitions[k] = next
		return next
	}

	return c.newShapeFrom(shape, key)
}

func (c *ShapeCache) nextShapeID() uint64 {
	c.nextID++
	return c.nextID
}

func (c *ShapeCache) newShape(fields map[string]int, names []string) *fastShape {
	if fields == nil {
		fields = make(map[string]int)
	}

	if names == nil {
		names = make([]string, 0)
	}

	return &fastShape{
		id:     c.nextShapeID(),
		fields: fields,
		names:  names,
	}
}

func (c *ShapeCache) newShapeFrom(prev *fastShape, key string) *fastShape {
	fields := maps.Clone(prev.fields)

	slot := len(prev.names)
	fields[key] = slot

	names := slices.Concat(prev.names, []string{key})

	return c.newShape(fields, names)
}
