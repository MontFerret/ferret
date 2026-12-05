// Package sdk is the supported authoring layer for Ferret modules and host values.
//
// Module authors can construct callback-backed modules with NewModule, register
// declarative, arity-overloaded function definitions with RegisterFunctions,
// and adapt typed runtime functions with Bind0 through Bind4. Fixed arities take
// precedence over variadic fallbacks. Host-function names are case-insensitive
// in FQL and have one canonical lowercase qualified name, including namespace
// segments. The binders intentionally operate
// on runtime.Value types; the SDK does not invoke arbitrary native Go functions
// through reflection.
//
// Encode, Decode, DecodeValue, DecodeArg, and Codec provide context-aware
// conversion at host boundaries. Decode options can require a root runtime
// type, restrict tagged root fields, reject unknown fields, and distinguish
// explicit None from omitted configuration. HostValue represents opaque
// wrapper identity with identity-only equality, while IterableValue,
// IteratorValue, SliceView, and MapView opt in to only the additional runtime
// capabilities they implement.
//
// Acquire and AcquireHost admit fresh resources through an issued invocation.
// HostResource combines opaque host-value behavior with one canonical
// acquisition. Passing, storing, copying, or returning a value preserves
// its existing ownership. Use HostValue for borrowed targets.
//
// The sdktest subpackage provides an engine-backed black-box test harness and
// an isolated managed invocation scope. Production VM callbacks have
// reject-only admission until the ownership cutover in Task 2.7e.
package sdk
