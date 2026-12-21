package cli

import (
	"runtime/debug"
	"testing"
)

func TestModuleVersion(t *testing.T) {
	if got := moduleVersion(nil); got != "dev" {
		t.Errorf("no build info: %q", got)
	}
	for in, want := range map[string]string{"": "dev", "(devel)": "dev", "v0.1.0": "v0.1.0"} {
		info := &debug.BuildInfo{Main: debug.Module{Version: in}}
		if got := moduleVersion(info); got != want {
			t.Errorf("moduleVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
