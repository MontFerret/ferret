package main

// Keep root metadata in the same allocation as its boundary. Children need
// neither a mutex nor an int limit. The link to metadata is nil on children.
func compact(dir string) {
	edit(dir+boundary,
		`limit  int // on a child -1 marks a destination boundary
		mu     sync.Mutex
		state  atomic.Uint32`, `*rootFields
  state atomic.Uint32
  destination bool`,
		"// Linked until the last callback returns.", `rootFields struct {
   mu sync.Mutex
   limit int
  }
  execution struct {
   boundary Boundary
   fields rootFields
  }

  // Linked until the last callback returns.`,
		`func Begin(ctx context.Context, p Policy) *Boundary {
	s := &Boundary{parent: ctx, limit: p.Limit}`, `// BeginFresh creates a new authority with no previous account.
func BeginFresh(ctx context.Context, limit int) *Boundary {
  run := &execution{
   boundary: Boundary{parent: ctx},
   fields: rootFields{limit: limit},
  }
  run.boundary.rootFields = &run.fields

  return &run.boundary
}

func Begin(ctx context.Context, p Policy) *Boundary {
  s := BeginFresh(ctx, p.Limit)
`,
		"if build {\n\t\ts.limit = -1\n\t}", "s.destination = build")
	edit(dir+acquire, "mode == Destination && s.limit != -1", "mode == Destination && !s.destination")
	edit(dir+"/pkg/sdk/acquisition.go", "lifetime.Begin(ctx, lifetime.Policy{Limit: limit})", "lifetime.BeginFresh(ctx, limit)")
	edit(dir+"/pkg/vm/vm.go", "lifetime.Begin(ctx, lifetime.Policy{Limit: vm.config.limit})", "lifetime.BeginFresh(ctx, vm.config.limit)")

	// The active guard already owns exactly one embedded boundary. No pointer
	// to the same field is needed. The control retains its storage.
	edit(dir+"/pkg/vm/guard.go",
		"scope    *lifetime.Boundary\n", "",
		`h := it.scope
	it.Iterator = data.Iterator{}
	it.scope = nil
	return h.End()`, `it.Iterator = data.Iterator{}
  if !lifetime.Automatic {
   return nil
  }

  return it.embedded.End()`,
		`if p := lifetime.Lookup(ctx); p != nil {
			if n := len(s.guards); n > 0 {
				p = s.guards[n-1].it.scope
			}
			it.embedded.Init(ctx, p, false)
			it.scope = &it.embedded
		}
		if it.scope == nil {`, `p := lifetime.Lookup(ctx)
  if p == nil {`,
		"ctx = it.scope", `if n := len(s.guards); n > 0 {
   p = &s.guards[n-1].it.embedded
  }

  it.embedded.Init(ctx, p, false)
  ctx = &it.embedded`)
}
