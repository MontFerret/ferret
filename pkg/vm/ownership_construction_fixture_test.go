package vm

import (
	"context"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type (
	constructionList struct {
		runtime.List
		grant runtime.DestinationGrant[runtime.List]
	}

	constructionMap struct {
		runtime.Map
		grant runtime.DestinationGrant[runtime.Map]
	}

	builtList struct {
		runtime.List
		release func() error
	}

	builtMap struct {
		runtime.Map
		release func() error
	}
)

func (l *constructionList) Copy() runtime.Value { return l }

func (l *constructionList) Destination(context.Context) (runtime.DestinationGrant[runtime.List], error) {
	return l.grant, nil
}

func (m *constructionMap) Copy() runtime.Value { return m }

func (m *constructionMap) Destination(context.Context) (runtime.DestinationGrant[runtime.Map], error) {
	return m.grant, nil
}

func (l *builtList) Close() error { return l.release() }

func (m *builtMap) Close() error { return m.release() }
