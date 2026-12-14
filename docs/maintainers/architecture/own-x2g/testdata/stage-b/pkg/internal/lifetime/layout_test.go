package lifetime

import (
	"reflect"
	"strconv"
	"testing"
)

// Both shapes must stay within the 48-byte allocation class on 64-bit
// targets, with the limit still a full int.
func TestScopeLayout(t *testing.T) {
	root, scope := reflect.TypeFor[Root](), reflect.TypeFor[Boundary]()
	limit, _ := root.FieldByName("limit")
	t.Logf("Root %d Boundary %d node %d account %d record %d", root.Size(), scope.Size(),
		reflect.TypeFor[node]().Size(), reflect.TypeFor[account]().Size(), reflect.TypeFor[record]().Size())
	if strconv.IntSize == 64 && (root.Size() > 48 || scope.Size() > 48) {
		t.Fatal("a boundary left the 48-byte class")
	}
	if limit.Type.Kind() != reflect.Int {
		t.Fatal("the limit no longer covers the legal int range")
	}
}
