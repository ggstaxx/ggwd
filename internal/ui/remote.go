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

package ui

import (
	"errors"

	"github.com/ggstaxx/ggwd/internal/colormode"
)

// RemoteMenuItem describes one entry of an app's native menu bar forwarded to a remote viewer.
type RemoteMenuItem struct {
	Title                 string
	Separator             bool
	Items                 []RemoteMenuItem
	ID                    int
	Key                   string
	Cmd, Shift, Alt, Ctrl bool
	Enabled               bool
	Checked               bool
}

// RemoteTray describes a system tray icon forwarded to a remote viewer.
type RemoteTray struct {
	Icon     []byte
	Template bool
	Title    string
	Tooltip  string
	Menu     []RemoteMenuItem
	ClickID  int
}

// RemoteDialogFilter restricts selectable file extensions in a forwarded file dialog.
type RemoteDialogFilter struct {
	Name       string
	Extensions []string
}

// RemoteDialogRequest describes a native modal file or message dialog forwarded to a viewer.
type RemoteDialogRequest struct {
	Kind        uint8
	Title       string
	Directory   string
	FileName    string
	Filters     []RemoteDialogFilter
	MessageKind uint8
	Detail      string
	Buttons     []string
}

// RemoteDialogResult is the viewer's answer to a forwarded dialog request.
type RemoteDialogResult struct {
	Status uint8
	Paths  []string
	Button int
	Error  string
}

type remoteTrayOp struct {
	key    int
	tray   RemoteTray
	remove bool
}

// remoteBackend runs the app with its window shown by a viewer process (see package
// ggwd/remote). It is chosen at run time, by RunApp, among the backends of the build: the desktop
// backend's methods that an app reaches once it runs hand over to it first, which is all the
// desktop files know of it. A build without the ggwd_remote tag links none, and those hand-overs
// are never taken.
type remoteBackend interface {
	runApp(app App, options *RunOptions) error
	newWindow(o *WindowOptions, handle any) (AppWindow, error)
	wakeLoop()
	runOnMainThread(f func())
	appendMonitors(monitors []*Monitor) []*Monitor
	monitorDeviceScaleFactor() float64
	clipboardText() (string, error)
	setClipboardText(text string) error
	setPreferredColorMode(mode colormode.ColorMode)
	setDockIcon(visible bool)
	setMenu(items []RemoteMenuItem)
	setMenuItemEnabled(id int, enabled bool)
	setMenuItemChecked(id int, checked bool)
	setTray(key int, tray RemoteTray)
	removeTray(key int)
	supportsRichRemote() bool
	showContextMenu(win AppWindow, x, y float64, items []RemoteMenuItem) (int, bool)
	showDialog(win AppWindow, req RemoteDialogRequest) (RemoteDialogResult, error)
	startFileDrag(win AppWindow, paths []string, iconPNG []byte, onEnd func(dropped bool)) (uint8, error)
	setSemantics(win AppWindow, data []byte)
	setSemanticsHandler(win AppWindow, onWanted func(active bool), onAction func(data []byte))
}

// newRemoteBackend is set by the remote backend, when it is linked in. It returns nil unless the
// environment asks for the app to run remotely.
var newRemoteBackend func(u *UserInterface) remoteBackend

// remoteEnvActive reports whether the remote backend is linked and the environment asks for remote
// mode, even before RunApp has called startRemote. Used to prevent pre-Run local GLFW initialization.
var remoteEnvActive func() bool

type remoteHolder struct {
	b remoteBackend
}

func (u *UserInterface) remoteBackend() remoteBackend {
	if h := u.remote.Load(); h != nil {
		return h.b
	}
	return nil
}

func (u *UserInterface) setRemoteBackend(b remoteBackend) {
	if b == nil {
		u.remote.Store(nil)
		return
	}
	u.remote.Store(&remoteHolder{b: b})
}

func (u *UserInterface) discardPendingRemoteMenuState() {
	u.remoteMenuMu.Lock()
	u.pendingRemoteMenu = nil
	u.pendingRemoteTrays = nil
	u.remoteMenuMu.Unlock()
}

// Remote reports whether the app runs remotely.
func (u *UserInterface) Remote() bool {
	return u.remoteBackend() != nil
}

// startRemote makes u run remotely if the remote backend is linked in and the environment asks
// for it, and reports whether it does. RunApp calls it before anything of the desktop is set up.
func (u *UserInterface) startRemote() bool {
	if newRemoteBackend == nil {
		return false
	}
	rb := newRemoteBackend(u)
	u.setRemoteBackend(rb)
	return rb != nil
}

func cloneRemoteMenuItems(items []RemoteMenuItem) []RemoteMenuItem {
	if items == nil {
		return nil
	}
	out := make([]RemoteMenuItem, len(items))
	for i := range items {
		out[i] = items[i]
		out[i].Items = cloneRemoteMenuItems(items[i].Items)
	}
	return out
}

// SetRemoteMenu replaces the remote viewer's native menu bar. It does nothing when not running
// remotely.
func (u *UserInterface) SetRemoteMenu(items []RemoteMenuItem) {
	if rb := u.remoteBackend(); rb != nil {
		rb.setMenu(items)
		return
	}
	if u.isRunning() || u.isTerminated() {
		return
	}
	cp := cloneRemoteMenuItems(items)
	u.remoteMenuMu.Lock()
	u.pendingRemoteMenu = &cp
	u.remoteMenuMu.Unlock()
}

// SetRemoteMenuItemEnabled updates whether menu action id is enabled in the remote viewer.
func (u *UserInterface) SetRemoteMenuItemEnabled(id int, enabled bool) {
	if rb := u.remoteBackend(); rb != nil {
		rb.setMenuItemEnabled(id, enabled)
	}
}

// SetRemoteMenuItemChecked updates whether menu action id is checked in the remote viewer.
func (u *UserInterface) SetRemoteMenuItemChecked(id int, checked bool) {
	if rb := u.remoteBackend(); rb != nil {
		rb.setMenuItemChecked(id, checked)
	}
}

// SetRemoteMenuHandler registers fn to be called when the remote viewer activates a menu action.
func (u *UserInterface) SetRemoteMenuHandler(fn func(id int)) {
	u.remoteMenuMu.Lock()
	u.remoteMenuFn = fn
	u.remoteMenuMu.Unlock()
}

func cloneRemoteTray(t RemoteTray) RemoteTray {
	if len(t.Icon) > 0 {
		t.Icon = append([]byte(nil), t.Icon...)
	}
	t.Menu = cloneRemoteMenuItems(t.Menu)
	return t
}

// SetRemoteTray installs or replaces the tray icon named key in the remote viewer.
func (u *UserInterface) SetRemoteTray(key int, tray RemoteTray) {
	if rb := u.remoteBackend(); rb != nil {
		rb.setTray(key, tray)
		return
	}
	if u.isRunning() || u.isTerminated() {
		return
	}
	cp := cloneRemoteTray(tray)
	u.remoteMenuMu.Lock()
	u.pendingRemoteTrays = append(u.pendingRemoteTrays, remoteTrayOp{key: key, tray: cp})
	u.remoteMenuMu.Unlock()
}

// RemoveRemoteTray removes the tray icon named key from the remote viewer.
func (u *UserInterface) RemoveRemoteTray(key int) {
	if rb := u.remoteBackend(); rb != nil {
		rb.removeTray(key)
		return
	}
	if u.isRunning() || u.isTerminated() {
		return
	}
	u.remoteMenuMu.Lock()
	u.pendingRemoteTrays = append(u.pendingRemoteTrays, remoteTrayOp{key: key, remove: true})
	u.remoteMenuMu.Unlock()
}

// RemoteRichSupported reports whether the connected remote viewer supports v9 rich remote
// features (context menus, native dialogs, outbound file drags, and accessibility bridging).
func (u *UserInterface) RemoteRichSupported() bool {
	rb := u.remoteBackend()
	return rb != nil && rb.supportsRichRemote()
}

// ShowRemoteContextMenu shows a native popup menu on the remote viewer window owning win.
func (u *UserInterface) ShowRemoteContextMenu(win AppWindow, x, y float64, items []RemoteMenuItem) (int, bool) {
	rb := u.remoteBackend()
	if rb == nil {
		return 0, false
	}
	return rb.showContextMenu(win, x, y, items)
}

// ShowRemoteDialog presents a native modal dialog owned by win on the remote viewer.
func (u *UserInterface) ShowRemoteDialog(win AppWindow, req RemoteDialogRequest) (RemoteDialogResult, error) {
	rb := u.remoteBackend()
	if rb == nil {
		return RemoteDialogResult{}, errors.ErrUnsupported
	}
	return rb.showDialog(win, req)
}

// StartRemoteFileDrag starts an outbound OS file drag on the remote viewer window owning win.
func (u *UserInterface) StartRemoteFileDrag(win AppWindow, paths []string, iconPNG []byte, onEnd func(dropped bool)) (uint8, error) {
	rb := u.remoteBackend()
	if rb == nil {
		return 0, errors.ErrUnsupported
	}
	return rb.startFileDrag(win, paths, iconPNG, onEnd)
}

// SetRemoteSemantics sends an opaque accessibility tree snapshot for win to the remote viewer.
func (u *UserInterface) SetRemoteSemantics(win AppWindow, data []byte) {
	if rb := u.remoteBackend(); rb != nil {
		rb.setSemantics(win, data)
	}
}

// SetRemoteSemanticsHandler registers per-window callbacks for SemanticsWanted and PerformAction.
func (u *UserInterface) SetRemoteSemanticsHandler(win AppWindow, onWanted func(active bool), onAction func(data []byte)) {
	if rb := u.remoteBackend(); rb != nil {
		rb.setSemanticsHandler(win, onWanted, onAction)
	}
}
