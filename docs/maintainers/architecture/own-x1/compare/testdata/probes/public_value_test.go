package ownx1_test

import (
	"errors"

	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

type publicValue struct {
	runtime.Value
	closes, reads int
}

func (v *publicValue) Copy() runtime.Value { return v }

func (v *publicValue) MarshalJSON() ([]byte, error) {
	v.reads++

	if v.closes != 0 {
		return nil, errors.New("read after close")
	}

	return []byte("42"), nil
}

func (v *publicValue) Close() error {
	v.closes++

	return nil
}
