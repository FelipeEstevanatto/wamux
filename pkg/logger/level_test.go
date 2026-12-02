package logger

import (
	"path/filepath"
	"testing"

	"github.com/felipeestevanatto/wamux/pkg/config"
)

func TestLogLevelFiltersLines(t *testing.T) {
	cases := map[string][]string{
		"DEBUG": {"DEBUG", "INFO", "WARN", "ERROR"},
		"INFO":  {"INFO", "WARN", "ERROR"},
		"":      {"INFO", "WARN", "ERROR"}, // the default
		"WARN":  {"WARN", "ERROR"},
		"ERROR": {"ERROR"},
	}
	for level, want := range cases {
		t.Run("level "+level, func(t *testing.T) {
			dir := t.TempDir()
			l := newLogger("inst", &config.Config{LogDirectory: dir, LogMaxSize: 100, LogMaxBackups: 1, LogMaxAge: 1, LogLevel: level})
			l.LogDebug("d")
			l.LogInfo("i")
			l.LogWarn("w")
			l.LogError("e")
			l.Flush()
			_ = l.Close()

			var got []string
			for _, e := range readLines(t, filepath.Join(dir, "inst", "instance.log")) {
				got = append(got, e.Level)
			}
			if len(got) != len(want) {
				t.Fatalf("wrote %v, want %v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("wrote %v, want %v", got, want)
				}
			}
			if l.Enabled("DEBUG") != (level == "DEBUG") {
				t.Fatalf("Enabled(DEBUG) = %v at %q", l.Enabled("DEBUG"), level)
			}
		})
	}
}
