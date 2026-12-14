package pluginproxy

import (
	"testing"
	"time"
)

func TestOptionsFromEnvModes(t *testing.T) {
	cases := map[string]Mode{
		"":        ModeObserve,
		"observe": ModeObserve,
		"shadow":  ModeObserve,
		"enforce": ModeEnforce,
		"true":    ModeEnforce,
		"1":       ModeEnforce,
		"off":     ModeOff,
		"false":   ModeOff,
		"0":       ModeOff,
		"bogus":   ModeObserve,
	}
	for value, want := range cases {
		t.Run(value, func(t *testing.T) {
			t.Setenv("GOSTC_PLUGIN_CACHE", value)
			if got := OptionsFromEnv().Mode; got != want {
				t.Fatalf("mode = %q, want %q", got, want)
			}
		})
	}
}

func TestOptionsFromEnvNumbers(t *testing.T) {
	t.Setenv("GOSTC_PLUGIN_CACHE_TTL_SEC", "42")
	t.Setenv("GOSTC_PLUGIN_PANEL_TIMEOUT_SEC", "2")
	t.Setenv("GOSTC_PLUGIN_CACHE_MAX", "7")
	opts := OptionsFromEnv()
	if opts.TTL != 42*time.Second {
		t.Fatalf("TTL = %s", opts.TTL)
	}
	if opts.PanelTimeout != 2*time.Second {
		t.Fatalf("timeout = %s", opts.PanelTimeout)
	}
	if opts.MaxEntries != 7 {
		t.Fatalf("max = %d", opts.MaxEntries)
	}
}

func TestOptionsFromEnvInvalidNumbersKeepDefaults(t *testing.T) {
	t.Setenv("GOSTC_PLUGIN_CACHE_TTL_SEC", "oops")
	t.Setenv("GOSTC_PLUGIN_PANEL_TIMEOUT_SEC", "-3")
	t.Setenv("GOSTC_PLUGIN_CACHE_MAX", "0")
	opts := OptionsFromEnv()
	if opts.TTL != 10*time.Minute || opts.PanelTimeout != 3*time.Second || opts.MaxEntries != 5000 {
		t.Fatalf("invalid env should keep defaults, got %+v", opts)
	}
}

func TestOptionsNormalized(t *testing.T) {
	opts := Options{}.normalized()
	if opts.Mode != ModeObserve || opts.TTL <= 0 || opts.PanelTimeout <= 0 || opts.MaxEntries <= 0 {
		t.Fatalf("unexpected normalized options: %+v", opts)
	}
	if opts.Now == nil || opts.Logf == nil {
		t.Fatal("hooks must be non-nil")
	}
}
