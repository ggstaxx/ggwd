package ui

import (
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ggstaxx/ggwd/renderer"
	"github.com/ggstaxx/ggwd/renderer/renderertest"
)

type frameHandler func(Event) error

func (h frameHandler) HandleEvent(ev Event) error { return h(ev) }

func TestForcedFrame(t *testing.T) {
	r := new(renderertest.Fake)
	s, err := r.NewSurface(renderer.Target{}, false)
	if err != nil {
		t.Fatal(err)
	}
	u := &UserInterface{renderer: r, app: frameHandler(func(ev Event) error {
		switch e := ev.(type) {
		case ResizeEvent:
			r.Record("resize")
		case FrameEvent:
			r.Record("draw")
			if e.Surface != s || e.Width != 160 || e.Height != 120 || e.Scale != 2 {
				t.Errorf("unexpected frame %+v", e)
			}
		default:
			t.Errorf("unexpected event %T", ev)
		}
		return nil
	})}
	c := newEventContext(u.app, nil)
	c.setSurface(s)
	c.frameRequested.Store(false)
	u.pushEvent(ResizeEvent{})
	if err := c.forceUpdateFrame(160, 120, 2, u); err != nil {
		t.Fatal(err)
	}
	if ran, err := c.renderFrame(r, 160, 120, 2, false); ran || err != nil {
		t.Fatalf("unrequested frame ran=%v err=%v", ran, err)
	}
	renderertest.CheckCalls(t, r, "NewSurface", "resize", "BeginFrame", "Prepare", "draw", "End", "Submit", "FinishForcedFrame")
	calls := r.Calls()
	if len(calls) != 8 || !calls[6].Present || calls[3].Width != 160 || calls[3].Height != 120 {
		t.Errorf("unexpected prepare or submit: %+v", calls)
	}
}

func TestFrameHandlerErrorEndsFrame(t *testing.T) {
	r := new(renderertest.Fake)
	failure := errors.New("handler failed")
	u := &UserInterface{renderer: r, app: frameHandler(func(Event) error { r.Record("handler"); return failure })}
	u.backgroundFrame.Store(true)
	if err := u.runBackgroundFrame(); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err := u.runBackgroundFrame(); err != nil {
		t.Fatal(err)
	}
	c := newEventContext(u.app, nil)
	s, err := r.NewSurface(renderer.Target{}, false)
	if err != nil {
		t.Fatal(err)
	}
	c.setSurface(s)
	if ran, err := c.renderFrame(r, 10, 10, 1, false); ran || !errors.Is(err, failure) {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
	renderertest.CheckCalls(t, r, "BeginFrame", "handler", "End", "NewSurface", "BeginFrame", "Prepare", "handler", "End")
}

func TestOccludedPresentPacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &renderertest.Fake{Result: renderer.SubmitResult{Occluded: true}}
		start := time.Now()
		p := framePacer{lastSwapBufferTime: start, vsyncIgnoredCount: 29}
		if err := p.flushCommandsAndWait(r, true, false, 240); err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(start); elapsed != time.Second/60 || p.vsyncIgnoredCount != 0 || p.vsyncIgnored {
			t.Errorf("occluded present took %v, pacer %+v", elapsed, p)
		}
		renderertest.CheckCalls(t, r, "Submit")
		if !r.Calls()[0].Present {
			t.Error("expected a present")
		}
	})
}

// TestEventPassPacing presents a frame and then runs an iteration that only served events. A frame
// requested in the sleep of that iteration must still reach the next refresh of a 120 Hz display.
func TestEventPassPacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := new(renderertest.Fake)
		p := framePacer{lastSwapBufferTime: time.Now()}
		time.Sleep(time.Second / 120)
		if err := p.flushCommandsAndWait(r, true, false, 120); err != nil {
			t.Fatal(err)
		}
		presented := time.Now()
		if err := p.flushCommandsAndWait(r, false, true, 120); err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(presented); elapsed > time.Millisecond {
			t.Errorf("the iteration ended %v after the present, want at most %v", elapsed, time.Millisecond)
		}
	})
}

// TestUnshownFramePacing runs frames that are not presented, as those of a hidden window. Nothing
// else paces them.
func TestUnshownFramePacing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := new(renderertest.Fake)
		start := time.Now()
		p := framePacer{lastSwapBufferTime: start}
		for range 6 {
			if err := p.flushCommandsAndWait(r, false, false, 120); err != nil {
				t.Fatal(err)
			}
		}
		if elapsed, want := time.Since(start), 6*(time.Second/60); elapsed != want {
			t.Errorf("6 frames took %v, want %v", elapsed, want)
		}
	})
}

func TestNoneStillRunsFrame(t *testing.T) {
	c := newEventContext(frameHandler(func(ev Event) error {
		if ev.(FrameEvent).Surface != nil {
			t.Error("None supplied a surface")
		}
		return nil
	}), nil)
	if ran, err := c.renderFrame(renderer.None, 8, 4, 1, false); !ran || err != nil {
		t.Fatalf("ran=%v err=%v", ran, err)
	}
}
