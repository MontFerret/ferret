// Package codecutil owns the built-in codecs' bounded I/O, cancellation
// checkpoints, borrowed adoption callbacks, and acquired iterator cleanup.
// It does not change the public reader/writer contract.
package codecutil

import (
	"bytes"
	"context"
	"io"
	"reflect"
	"strings"

	"github.com/MontFerret/ferret/v2/pkg/internal/encodingownership"
	"github.com/MontFerret/ferret/v2/pkg/internal/invocation"
	"github.com/MontFerret/ferret/v2/pkg/runtime"
)

// ChunkSize bounds payload writes and reader requests between checkpoints.
const ChunkSize = 4096

type (
	// Operation samples traversal cancellation every 256 values or tokens. I/O and
	// fallback boundaries can check directly without adding ctx.Err to hot loops.
	Operation struct {
		ctx      context.Context
		done     <-chan struct{}
		steps    uint8
		explicit bool
	}

	// Writer detects short writes and stops forwarding after the first failure.
	Writer struct {
		Dst     io.Writer
		err     error
		Op      Operation
		pending int
		byte    [1]byte
	}

	// BufferWriter borrows an exact bytes.Buffer and shares all cancellation,
	// error, and byte-accounting state with its embedded base writer.
	BufferWriter struct {
		Buffer *bytes.Buffer
		Writer
	}

	// Reader observes non-EOF errors even when a decoder accepts accompanying data.
	Reader struct {
		Src io.Reader
		err error
		Op  Operation
	}

	// adopterContext keeps the cached callback without enlarging Operation.
	// Its parent retains the original cancellation and context-value behavior.
	adopterContext struct {
		context.Context
		// masked caches the operation's context without its adopter.
		masked context.Context
		adopt  func(runtime.Value, bool)
	}

	scannerReader struct {
		*Reader
		scanner io.ByteScanner
	}
)

// NewOperation validates arguments and initializes borrowed operation state.
// Callers check cancellation explicitly: encoders first bind the adopter and
// discover the stored root; decoders check before hooks or reads.
func NewOperation(ctx context.Context, input any, name string) (Operation, error) {
	if ctx == nil {
		return Operation{}, runtime.Error(runtime.ErrInvalidArgument, "codec context is nil")
	}

	value := reflect.ValueOf(input)
	isNil := !value.IsValid()
	if !isNil {
		switch value.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
			isNil = value.IsNil()
		}
	}

	if isNil {
		return Operation{}, runtime.Errorf(runtime.ErrInvalidArgument, "codec %s is nil", name)
	}

	return Operation{ctx: ctx, done: ctx.Done()}, nil
}

// BindTraversal samples the ownership policy once after operation validation.
func (op *Operation) BindTraversal() {
	adopt, explicit := encodingownership.TraversalFromContext(op.ctx)
	op.explicit = explicit
	if adopt != nil {
		op.ctx = &adopterContext{Context: op.ctx, adopt: adopt}
	}
}

// VisitorContext preserves a host map's I/O context. Only the issued
// materializer capability carries admission. A replacement context keeps its
// presentation and cancellation semantics without lending foreign authority.
func (op *Operation) VisitorContext(visitor context.Context, stored bool) context.Context {
	if stored || !op.explicit || invocation.SameAuthority(op.ctx, visitor) {
		return visitor
	}
	return encodingownership.WithExplicitTraversal(visitor)
}

// HasValueAdopter reports whether native values must pass through the visitor.
func (op *Operation) HasValueAdopter() bool {
	_, ok := op.ctx.(*adopterContext)

	return ok
}

// SuspendAdoption stops reporting discovered values until the returned context
// is passed to ResumeAdoption. Cancellation sampling continues across both calls.
func (op *Operation) SuspendAdoption() context.Context {
	previous := op.ctx
	if ctx, ok := previous.(*adopterContext); ok {
		op.ctx = ctx.Context
	}

	return previous
}

// ResumeAdoption restores the context returned by SuspendAdoption.
func (op *Operation) ResumeAdoption(previous context.Context) {
	op.ctx = previous
}

// PrivateContext returns ctx without the value adopter, for values that the
// operation does not report. Call it before SuspendAdoption.
func (op *Operation) PrivateContext(ctx context.Context) context.Context {
	own, ok := op.ctx.(*adopterContext)
	if !ok {
		return ctx
	}

	// Most values receive the operation's own context, so mask it only once.
	// Only pointers are always safe to compare.
	if reflect.TypeOf(own.Context).Kind() != reflect.Pointer || ctx != own.Context {
		return encodingownership.WithoutValueAdopter(ctx)
	}

	if own.masked == nil {
		own.masked = encodingownership.WithoutValueAdopter(ctx)
	}

	return own.masked
}

// Adopt registers a visit, optionally discovering concrete stored descendants.
// Acquisition boundaries and abandoned containers request discovery; ordinary
// recursive visits register directly to keep hook-free traversal linear.
func (op *Operation) Adopt(value runtime.Value, stored bool) {
	if ctx, ok := op.ctx.(*adopterContext); ok {
		ctx.adopt(value, stored)
	}
}

func (op *Operation) Check() error {
	if op.done == nil {
		return nil
	}

	select {
	case <-op.done:
		return op.ctx.Err()
	default:
		return nil
	}
}

func (op *Operation) Step() error {
	op.steps++
	if op.steps == 0 {
		return op.checkTraversal()
	}

	return nil
}

func (w *Writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}

	if len(p) <= ChunkSize {
		if w.advance(len(p)) {
			w.err = w.Op.Check()
			if w.err != nil {
				return 0, w.err
			}
		}

		if buffer, ok := w.Dst.(*bytes.Buffer); ok {
			return buffer.Write(p)
		}

		n, err := w.Dst.Write(p)
		if err == nil && n != len(p) {
			err = io.ErrShortWrite
		}

		w.err = err

		return n, err
	}

	return w.writeChunks(p)
}

func (w *Writer) WriteByte(value byte) error {
	if w.err != nil {
		return w.err
	}

	if buffer, ok := w.Dst.(*bytes.Buffer); ok {
		if w.advance(1) {
			w.err = w.Op.Check()
			if w.err != nil {
				return w.err
			}
		}

		return buffer.WriteByte(value)
	}

	w.byte[0] = value
	_, err := w.Write(w.byte[:])

	return err
}

func (w *Writer) Error() error {
	return w.err
}

func (w *BufferWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}

	if len(p) > ChunkSize {
		return w.writeChunks(p)
	}

	if w.advance(len(p)) {
		w.err = w.Op.Check()
		if w.err != nil {
			return 0, w.err
		}
	}

	return w.Buffer.Write(p)
}

func (w *BufferWriter) WriteByte(value byte) error {
	if w.err != nil {
		return w.err
	}

	if w.advance(1) {
		w.err = w.Op.Check()
		if w.err != nil {
			return w.err
		}
	}

	return w.Buffer.WriteByte(value)
}

func (r *Reader) Read(p []byte) (int, error) {
	if err := r.Op.Check(); err != nil {
		return 0, err
	}

	n, err := r.Src.Read(p[:min(len(p), ChunkSize)])
	r.recordError(err)

	return n, err
}

// Input preserves ByteScanner support, avoiding an extra MessagePack buffer for
// byte readers. Scanner reads use sampled cancellation rather than per-byte checks.
func (r *Reader) Input() io.Reader {
	// These standard readers have no non-EOF failures to observe. Preserve their
	// native fast path when the operation has no cancellation channel.
	if r.Op.done == nil {
		switch r.Src.(type) {
		case *bytes.Reader, *strings.Reader:
			return r.Src
		}
	}

	if scanner, ok := r.Src.(io.ByteScanner); ok {
		return &scannerReader{Reader: r, scanner: scanner}
	}

	return r
}

func (r *Reader) Error() error {
	return r.err
}

func (r *scannerReader) ReadByte() (byte, error) {
	if err := r.Op.Step(); err != nil {
		return 0, err
	}

	value, err := r.scanner.ReadByte()
	r.recordError(err)

	return value, err
}

func (r *scannerReader) UnreadByte() error {
	return r.scanner.UnreadByte()
}

func (r *Reader) recordError(err error) {
	// Only bare EOF is normal completion. An error joined with EOF can carry
	// another I/O cause even if the decoder consumes all accompanying data.
	if r.err == nil && err != nil && err != io.EOF {
		r.err = err
	}
}

// advance keeps the common byte-accounting path separate from cancellation.
func (w *Writer) advance(size int) bool {
	if w.Op.done == nil {
		return false
	}

	w.pending += size
	if w.pending < ChunkSize {
		return false
	}

	w.pending = 0

	return true
}

// Large payloads use the caller's writer directly between checkpoints, avoiding
// recursive small-write dispatch and buffer type checks for every chunk.
func (w *Writer) writeChunks(p []byte) (int, error) {
	written := 0

	for len(p) > 0 {
		size := min(len(p), ChunkSize)
		if w.advance(size) {
			w.err = w.Op.Check()
			if w.err != nil {
				return written, w.err
			}
		}

		n, err := w.Dst.Write(p[:size])
		written += n
		if err == nil && n != size {
			err = io.ErrShortWrite
		}

		w.err = err
		if err != nil {
			return written, err
		}

		p = p[size:]
	}

	return written, nil
}

// Keep the sampled check out of line so Step can inline into traversal loops.
//
//go:noinline
func (op *Operation) checkTraversal() error {
	return op.Check()
}
