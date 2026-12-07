//go:build smoke

package insights

// SmokeHooks lets the smoke test (ccviewer/smoke) choose the working directory
// of a run and see what the real CLI printed. It is called before the first
// run. No other build has it.
func (s *Service) SmokeHooks(dir string, output func(stdout []byte)) {
	s.runner.dir = dir
	s.runner.observe = output
}
