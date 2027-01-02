// Copyright 2026 The ggwd Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build !js

// Package eventpacetest checks that a frame requested just after an event is not late: the loop
// must not sleep for a 60 Hz frame after an iteration that only served events. It is a package of
// its own because it runs ggwd.Run, once a process.
package eventpacetest

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/ggstaxx/ggwd"
	"github.com/ggstaxx/ggwd/renderer"
)

func init() {
	// ggwd.Run runs on the main thread.
	runtime.LockOSThread()
}

const (
	// trials is how many frames are measured when none is soon.
	trials = 60
	// settle is how long the loop is left to come to rest before the first event of a trial. It sleeps
	// for up to 16.7ms after a background frame, which no display paces.
	settle = 50 * time.Millisecond
	// gap is the time from one event to the next, and from the last one to the request of the frame.
	gap = 2 * time.Millisecond
	// soon is less than what is left of a 60 Hz frame after the two gaps.
	soon = 6 * time.Millisecond
)

var (
	result error
	took   []time.Duration
)

// afterGap calls f once the gap is over. It does not use a timer: on macOS, the timers of a process
// with no visible window can be late by more than what is measured.
func afterGap(f func()) {
	start := time.Now()
	go func() {
		for time.Since(start) < gap {
		}
		f()
	}()
}

func TestMain(m *testing.M) {
	result = run()
	os.Exit(m.Run())
}

// run wakes the loop twice with no frame to run, then asks for a background frame and measures how
// long it takes to come. A loop that sleeps for a 60 Hz frame after an event counts it from the
// iteration before, so its sleep after the second event ends no sooner than 16.7ms after the first
// one. The window is hidden, so that no input wakes the loop.
func run() error {
	requested := make(chan time.Time, 1)
	request := func() {
		requested <- time.Now()
		ggwd.RequestBackgroundFrame()
	}
	var first time.Time // when the first event of the trial came
	late := 0           // how many requests came too late to measure
	deadline := time.Now().Add(20 * time.Second)
	return ggwd.Run(ggwd.HandlerFunc(func(ev ggwd.Event) error {
		if time.Now().After(deadline) {
			return fmt.Errorf("the trials did not end in 20s: %d requests came too late, the other frames took %v", late, took)
		}
		switch ev.(type) {
		case ggwd.StartEvent:
			_, err := ggwd.NewWindow(&ggwd.WindowOptions{Title: "ggwd event pace", Width: 160, Height: 120, Hidden: true})
			if err != nil {
				return err
			}
			time.AfterFunc(settle, ggwd.Wake)
		case ggwd.WakeEvent:
			if first.IsZero() {
				first = time.Now()
				afterGap(ggwd.Wake)
			} else {
				afterGap(request)
			}
		case ggwd.BackgroundFrameEvent:
			at := <-requested
			// A busy machine can make the request so late that the sleep is nearly over.
			if at.Sub(first) < time.Second/60-soon {
				took = append(took, time.Since(at))
				if took[len(took)-1] < soon || len(took) == trials {
					return ggwd.Termination
				}
			} else {
				late++
			}
			first = time.Time{}
			time.AfterFunc(settle, ggwd.Wake)
		}
		return nil
	}), &ggwd.RunOptions{Renderer: renderer.None})
}

// TestFrameAfterEvent needs one frame to be soon: a busy machine delays some of them, and the sleep
// delays all.
func TestFrameAfterEvent(t *testing.T) {
	if result != nil && !errors.Is(result, ggwd.Termination) {
		t.Fatal(result)
	}
	if len(took) == trials && took[trials-1] >= soon {
		t.Errorf("none of %d frames came within %v of its request: %v", trials, soon, took)
	}
	t.Logf("%v", took)
}
