package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestServiceLogOnlyForAppendedLogFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symbolic links")
	}
	for _, tc := range []struct{ name, flags, target, want string }{
		{"start script", "pos:\t0\nflags:\t0102001\n", "/opt/var/log/service.log", "/opt/var/log/service.log"},
		{"not appending", "flags:\t0100001\n", "/opt/var/log/service.log", ""},
		{"pipe", "flags:\t0102001\n", "pipe:[1]", ""},
		{"other file", "flags:\t0102001\n", "/opt/etc/config.yaml", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proc := t.TempDir()
			for _, d := range []string{"fd", "fdinfo"} {
				if err := os.Mkdir(filepath.Join(proc, d), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(proc, "fdinfo", "1"), []byte(tc.flags), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(tc.target, filepath.Join(proc, "fd", "1")); err != nil {
				t.Fatal(err)
			}
			if got := serviceLog(proc); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
