//go:build testbackend

package backend

import "context"

// The fake backend is compiled only under the `testbackend` build tag, so it
// never ships in a release binary. It lets the end-to-end test drive a real
// review without invoking a network-backed CLI. Run such tests with:
//
//	go test -tags testbackend ./...
func init() {
	Register("fake", func(_ Runner) Backend { return fakeBackend{} })
}

type fakeBackend struct{}

func (fakeBackend) Name() string { return "fake" }

func (fakeBackend) Available(context.Context) (bool, error) { return true, nil }

func (fakeBackend) Exec(_ context.Context, _ string, _ ExecOptions) (string, error) {
	return "### minor: example finding\n" +
		"- file: main.go:1\n" +
		"- issue: nothing actually wrong, this is a fixture\n" +
		"- suggestion: none\n\n" +
		"VERDICT: approve\n", nil
}
