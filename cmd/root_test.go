package cmd

import (
	"os"
	"testing"
)

func TestSetArgEnv(t *testing.T) {
	t.Cleanup(func() {
		os.Unsetenv("shtlarg1")
		os.Unsetenv("shtlarg2")
		os.Unsetenv("shtlargs")
	})

	setArgEnv([]string{"a b", "c"})

	if got := os.Getenv("shtlarg1"); got != "'a b'" {
		t.Errorf("shtlarg1 = %q, want %q", got, "'a b'")
	}
	if got := os.Getenv("shtlarg2"); got != "'c'" {
		t.Errorf("shtlarg2 = %q, want %q", got, "'c'")
	}
	if got := os.Getenv("shtlargs"); got != "'a b' 'c'" {
		t.Errorf("shtlargs = %q, want %q", got, "'a b' 'c'")
	}
}

func TestSetArgEnv_Empty(t *testing.T) {
	t.Cleanup(func() { os.Unsetenv("shtlargs") })
	setArgEnv(nil)
	if got := os.Getenv("shtlargs"); got != "" {
		t.Errorf("shtlargs = %q, want empty", got)
	}
}
