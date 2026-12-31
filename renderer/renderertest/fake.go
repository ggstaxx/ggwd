// Package renderertest provides a recording renderer and shared renderer contract tests.
package renderertest

import (
	"errors"
	"slices"
	"sync"

	"github.com/ggstaxx/ggwd/renderer"
)

// Call records one method invocation. Surface IDs start at one.
type Call struct {
	Method        string
	Surface       int
	Target        renderer.Target
	Transparent   bool
	State         renderer.WindowState
	Width, Height int
	Present       bool
}

// Fake records calls in order. Configure its fields before starting the loop.
// The zero value is ready to use.
type Fake struct {
	Needs  renderer.Needs
	Result renderer.SubmitResult
	Env    renderer.Env // populated by Start

	mu              sync.Mutex
	calls           []Call
	count           int
	active, stopped bool
}

// Calls returns a snapshot of the trace.
func (r *Fake) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.calls)
}

// Record adds a marker (e.g. handler entry or native window destruction).
func (r *Fake) Record(method string) { r.add(Call{Method: method}) }
func (r *Fake) add(c Call) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, c)
}
func (r *Fake) Start(e renderer.Env) (renderer.Needs, error) {
	r.mu.Lock()
	r.Env = e
	r.calls = append(r.calls, Call{Method: "Start"})
	needs := r.Needs
	r.mu.Unlock()
	return needs, nil
}
func (r *Fake) UseGLContext(renderer.GLContext) error { r.Record("UseGLContext"); return nil }
func (r *Fake) NewSurface(t renderer.Target, b bool) (renderer.Surface, error) {
	r.mu.Lock()
	r.count++
	id := r.count
	r.calls = append(r.calls, Call{Method: "NewSurface", Surface: id, Target: t, Transparent: b})
	r.mu.Unlock()
	return &surface{r, id}, nil
}
func (r *Fake) BeginFrame() (renderer.Frame, error) {
	r.mu.Lock()
	r.calls = append(r.calls, Call{Method: "BeginFrame"})
	if r.active || r.stopped {
		r.mu.Unlock()
		return nil, errors.New("renderertest: invalid BeginFrame")
	}
	r.active = true
	r.mu.Unlock()
	return frame{r}, nil
}
func (r *Fake) Submit(p bool) (renderer.SubmitResult, error) {
	r.mu.Lock()
	r.calls = append(r.calls, Call{Method: "Submit", Present: p})
	if r.active || r.stopped {
		r.mu.Unlock()
		return renderer.SubmitResult{}, errors.New("renderertest: invalid Submit")
	}
	res := r.Result
	r.mu.Unlock()
	return res, nil
}
func (r *Fake) FinishForcedFrame() error { r.Record("FinishForcedFrame"); return nil }
func (r *Fake) Idle() error              { r.Record("Idle"); return nil }
func (r *Fake) Stop() error {
	r.mu.Lock()
	r.calls = append(r.calls, Call{Method: "Stop"})
	r.stopped = true
	r.mu.Unlock()
	return nil
}

type frame struct{ r *Fake }

func (f frame) Prepare(s renderer.Surface, w, h int) bool {
	var id int
	if sf, ok := s.(*surface); ok && sf != nil {
		id = sf.id
	}
	f.r.add(Call{Method: "Prepare", Surface: id, Width: w, Height: h})
	return w > 0 && h > 0
}
func (f frame) End() error {
	f.r.mu.Lock()
	f.r.calls = append(f.r.calls, Call{Method: "End"})
	active := f.r.active
	stopped := f.r.stopped
	f.r.active = false
	f.r.mu.Unlock()
	if !active || stopped {
		return errors.New("renderertest: invalid End")
	}
	return nil
}

type surface struct {
	r  *Fake
	id int
}

func (s *surface) SetState(state renderer.WindowState) {
	s.r.add(Call{Method: "SetState", Surface: s.id, State: state})
}
func (s *surface) DrawableSize() (int, int, bool) {
	s.r.add(Call{Method: "DrawableSize", Surface: s.id})
	return 0, 0, false
}
func (s *surface) Release() { s.r.add(Call{Method: "Release", Surface: s.id}) }
func (s *surface) ReleaseSync() error {
	s.r.add(Call{Method: "ReleaseSync", Surface: s.id})
	return nil
}
