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
	"os"
	"runtime"
	"slices"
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
	// trials is how many frames are measured. The median leaves out those that a busy machine delays.
	trials = 21
	// settle is how long the loop is left to come to rest before an event: it sleeps for up to
	// 16.7ms after a background frame, which no display paces.
	settle = 18 * time.Millisecond
	// gap is the time from the event to the request of the frame.
	gap = 2 * time.Millisecond
	// late is less than what is left of a 60 Hz frame after settle and gap.
	late = 6 * time.Millisecond
)

var (
	result error
	took   []time.Duration
)

func TestMain(m *testing.M) {
	result = run()
	os.Exit(m.Run())
}

// run wakes the loop with no frame to run, then asks for a background frame and measures how long
// it takes to come. The window is hidden, so that no input wakes the loop.
func run() error {
	requested := make(chan time.Time, 1)
	request := func() {
		ggwd.Wake()
		time.Sleep(gap)
		requested <- time.Now()
		ggwd.RequestBackgroundFrame()
	}
	deadline := time.Now().Add(10 * time.Second)
	return ggwd.Run(ggwd.HandlerFunc(func(ev ggwd.Event) error {
		if time.Now().After(deadline) {
			return errors.New("the trials did not end in 10s")
		}
		switch ev.(type) {
		case ggwd.StartEvent:
			_, err := ggwd.NewWindow(&ggwd.WindowOptions{Title: "ggwd event pace", Width: 160, Height: 120, Hidden: true})
			if err != nil {
				return err
			}
			time.AfterFunc(settle, request)
		case ggwd.BackgroundFrameEvent:
			took = append(took, time.Since(<-requested))
			if len(took) == trials {
				return ggwd.Termination
			}
			time.AfterFunc(settle, request)
		}
		return nil
	}), &ggwd.RunOptions{Renderer: renderer.None})
}

func TestFrameAfterEvent(t *testing.T) {
	if result != nil && !errors.Is(result, ggwd.Termination) {
		t.Fatal(result)
	}
	if len(took) != trials {
		t.Fatalf("%d frames, want %d", len(took), trials)
	}
	slices.Sort(took)
	if median := took[trials/2]; median > late {
		t.Errorf("half of the frames came more than %v after their request, want at most %v: %v", median, late, took)
	}
	t.Logf("%v", took)
}
