package vm

// endRun tears a hand-built execution state down for tests that do not
// inspect the cleanup result.
func (s *execState) endRun() {
	_ = s.endRunWithError()
}
