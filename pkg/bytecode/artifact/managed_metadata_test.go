package artifact

import (
	"reflect"
	"testing"

	"github.com/MontFerret/ferret/v2/pkg/compiler"
	"github.com/MontFerret/ferret/v2/pkg/source"
)

// Managed traversal markers survive both formats unchanged.
func TestMarshalPreservesManagedMetadata(t *testing.T) {
	c, err := compiler.New()
	if err != nil {
		t.Fatal(err)
	}

	program, err := c.Compile(t.Context(), source.NewAnonymous(
		"LET a = (FOR x IN @src RETURN x) "+
			"LET b = WAITFOR EVENT 'tick' IN @obs WHEN LENGTH(a) > 0 TRIGGER () "+
			"RETURN WAITFOR EVENT 'tick' IN @obs WHEN LENGTH(a) > 0 TRIGGER () ON ERROR RETURN b"))
	if err != nil {
		t.Fatal(err)
	}

	if len(program.Metadata.ManagedLoops) == 0 || len(program.Metadata.CleanupHandlers) < 2 {
		t.Fatalf("markers = %v %v", program.Metadata.ManagedLoops, program.Metadata.CleanupHandlers)
	}

	for _, format := range []FormatID{FormatJSON, FormatMsgPack} {
		data, err := Marshal(program, WithFormat(format))
		if err != nil {
			t.Fatalf("format %d: Marshal() error = %v", format, err)
		}

		decoded, err := Unmarshal(data)
		if err != nil {
			t.Fatalf("format %d: Unmarshal() error = %v", format, err)
		}

		if !reflect.DeepEqual(decoded.Metadata.ManagedLoops, program.Metadata.ManagedLoops) ||
			!reflect.DeepEqual(decoded.Metadata.CleanupHandlers, program.Metadata.CleanupHandlers) {
			t.Fatalf("format %d: markers %v %v, want %v %v", format,
				decoded.Metadata.ManagedLoops, decoded.Metadata.CleanupHandlers,
				program.Metadata.ManagedLoops, program.Metadata.CleanupHandlers)
		}
	}
}
