package native_test

import (
	"errors"
	"image"
	"testing"

	"github.com/ggstaxx/ggwd"
	"github.com/ggstaxx/ggwd/native"
)

func TestNilWindowWaylandPortalHelpers(t *testing.T) {
	h, rel := native.ExportWaylandHandle(nil)
	if h != "" {
		t.Fatalf("ExportWaylandHandle(nil) handle = %q, want empty", h)
	}
	if rel == nil {
		t.Fatal("ExportWaylandHandle(nil) release is nil")
	}
	rel()

	if err := native.StartWaylandDrag(nil, []native.DragOffer{{MIME: "text/uri-list", Data: []byte("file:///a\r\n")}}, nil); !errors.Is(err, native.ErrUnsupported) || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("StartWaylandDrag(nil) = %v, want ErrUnsupported wrapping errors.ErrUnsupported", err)
	}

	if native.ActivateWithToken(nil, "tok") {
		t.Fatal("ActivateWithToken(nil, tok) = true, want false")
	}
	if native.ActivateWithToken(nil, "") {
		t.Fatal("ActivateWithToken(nil, \"\") = true, want false")
	}
}

func TestNilAndZeroWindowSafety(t *testing.T) {
	for _, w := range []*ggwd.Window{nil, {}} {
		if native.Handle(w) != 0 {
			t.Errorf("Handle(%#v) != 0", w)
		}
		if native.WaylandSurface(w) != 0 {
			t.Errorf("WaylandSurface(%#v) != 0", w)
		}
		if native.AccessibilityView(w) != 0 {
			t.Errorf("AccessibilityView(%#v) != 0", w)
		}
		if native.ContentView(w) != 0 {
			t.Errorf("ContentView(%#v) != 0", w)
		}
		if native.RenderView(w) != 0 {
			t.Errorf("RenderView(%#v) != 0", w)
		}
		if native.HasNativeChildFocus(w) {
			t.Errorf("HasNativeChildFocus(%#v) != false", w)
		}
		if native.MouseDownEvent(w) != 0 {
			t.Errorf("MouseDownEvent(%#v) != 0", w)
		}
		native.SetPassThroughRects(w, []image.Rectangle{image.Rect(0, 0, 10, 10)})
		native.FocusRenderView(w)
		native.SetAccessibilityHandlers(w, nil, nil)
		native.SetGetObjectHandler(w, nil)
		native.CancelMousePress(w)
	}
}
