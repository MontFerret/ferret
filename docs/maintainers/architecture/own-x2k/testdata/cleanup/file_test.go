package cleanup

import "github.com/MontFerret/ferret/v2/pkg/runtime"

type file struct {
	runtime.Value
	fault    error
	onClose  func()
	body     []byte
	attempts int
}

func newFile(fault error) *file {
	return &file{Value: runtime.Int(7), body: []byte("live"), fault: fault}
}

func (f *file) Close() error {
	f.attempts++
	f.body = nil
	if f.onClose != nil {
		f.onClose()
	}

	return f.fault
}
