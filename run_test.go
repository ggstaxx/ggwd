// Copyright 2026 The ggfx Authors
// SPDX-License-Identifier: Apache-2.0

package ggwd

import (
	"errors"
	"fmt"
	"math"
	"os"
	"testing"

	"github.com/ggstaxx/ggwd/internal/colormode"
	"github.com/ggstaxx/ggwd/internal/ui"
	"github.com/ggstaxx/ggwd/renderer"
)

// TestRunTouchEventsOption checks that WindowsOptions.TouchEvents reaches the ui options, and
// that touch events are off by default.
func TestRunTouchEventsOption(t *testing.T) {
	if toUIRunOptions(&RunOptions{}).TouchEvents {
		t.Error("TouchEvents of zero options = true, want false")
	}
	if !toUIRunOptions(&RunOptions{Windows: WindowsOptions{TouchEvents: true}}).TouchEvents {
		t.Error("TouchEvents = false with WindowsOptions.TouchEvents set, want true")
	}
}

func TestRunRejectsNilHandler(t *testing.T) {
	if err := Run(nil, &RunOptions{Renderer: renderer.None}); err == nil {
		t.Fatal("Run(nil, ...) = nil, want error")
	}
}

func TestWithoutTerminationPreservesTeardownErrors(t *testing.T) {
	teardownErr := errors.New("renderer stop failed")
	if got := withoutTermination(nil); got != nil {
		t.Fatalf("withoutTermination(nil) = %v, want nil", got)
	}
	if got := withoutTermination(Termination); got != nil {
		t.Fatalf("withoutTermination(Termination) = %v, want nil", got)
	}
	if got := withoutTermination(ui.RegularTermination); got != nil {
		t.Fatalf("withoutTermination(RegularTermination) = %v, want nil", got)
	}
	wrapped := fmt.Errorf("wrap: %w", Termination)
	if got := withoutTermination(wrapped); got != nil {
		t.Fatalf("withoutTermination(wrapped Termination) = %v, want nil", got)
	}
	joined := errors.Join(Termination, teardownErr)
	got := withoutTermination(joined)
	if !errors.Is(got, teardownErr) {
		t.Fatalf("withoutTermination(joined) = %v, want %v", got, teardownErr)
	}
	if errors.Is(got, Termination) {
		t.Fatalf("withoutTermination(joined) still wraps Termination: %v", got)
	}
}

func TestDefaultX11InstanceName(t *testing.T) {
	origArgs := os.Args
	t.Cleanup(func() { os.Args = origArgs })

	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "ggwd"},
		{[]string{""}, "ggwd"},
		{[]string{"/usr/bin/myapp"}, "myapp"},
		{[]string{"/tmp/.."}, "ggwd"},
		{[]string{"/tmp/..."}, "ggwd"},
		{[]string{"/tmp/.hidden"}, "ggwd"},
		{[]string{"/tmp/app.exe"}, "app"},
	} {
		os.Args = tc.args
		if got := defaultX11InstanceName(); got != tc.want {
			t.Errorf("defaultX11InstanceName(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestSizeLimitEdgeCases(t *testing.T) {
	for _, v := range []float64{0, -10, math.NaN(), math.Inf(1), math.Inf(-1), 0.4} {
		if got := sizeLimit(v); got != -1 {
			t.Errorf("sizeLimit(%v) = %d, want -1", v, got)
		}
	}
	if got := sizeLimit(100.6); got != 101 {
		t.Errorf("sizeLimit(100.6) = %d, want 101", got)
	}
}

func TestCloseEventKeepOpenZeroSafe(t *testing.T) {
	var ev CloseEvent
	ev.KeepOpen()
}

func TestSystemColorModeEventUpdatesCache(t *testing.T) {
	t.Cleanup(func() {
		theSystemColorCache.lastUpdated.Store(nil)
	})
	ev := eventFromUI(ui.SystemColorModeEvent{Mode: colormode.Dark})
	gotEv, ok := ev.(SystemColorModeEvent)
	if !ok || gotEv.Mode != ColorModeDark {
		t.Fatalf("eventFromUI = %#v, want SystemColorModeEvent{Dark}", ev)
	}
	if got := theSystemColorCache.get(); got != ColorModeDark {
		t.Fatalf("cached color mode = %v, want Dark", got)
	}
}
