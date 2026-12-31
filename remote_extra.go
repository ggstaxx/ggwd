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

package ggwd

import (
	"github.com/ggstaxx/ggwd/internal/ui"
	"github.com/ggstaxx/ggwd/remote"
)

// RemoteDialogKind identifies the modal dialog requested via ShowRemoteDialog.
type RemoteDialogKind = uint8

const (
	RemoteDialogOpenFile   RemoteDialogKind = remote.DialogOpenFile
	RemoteDialogOpenFiles  RemoteDialogKind = remote.DialogOpenFiles
	RemoteDialogPickFolder RemoteDialogKind = remote.DialogPickFolder
	RemoteDialogSaveFile   RemoteDialogKind = remote.DialogSaveFile
	RemoteDialogMessage    RemoteDialogKind = remote.DialogMessage
)

// RemoteDialogMessageKind identifies the icon/tone of a RemoteDialogMessage.
type RemoteDialogMessageKind = uint8

const (
	RemoteDialogMessageInfo     RemoteDialogMessageKind = remote.DialogMessageInfo
	RemoteDialogMessageWarning  RemoteDialogMessageKind = remote.DialogMessageWarning
	RemoteDialogMessageError    RemoteDialogMessageKind = remote.DialogMessageError
	RemoteDialogMessageQuestion RemoteDialogMessageKind = remote.DialogMessageQuestion
)

// RemoteDialogStatus describes the outcome of ShowRemoteDialog.
type RemoteDialogStatus = uint8

const (
	RemoteDialogOK          RemoteDialogStatus = remote.DialogOK
	RemoteDialogCanceled    RemoteDialogStatus = remote.DialogCanceled
	RemoteDialogUnsupported RemoteDialogStatus = remote.DialogUnsupported
	RemoteDialogError       RemoteDialogStatus = remote.DialogError
)

// RemoteDialogFilter restricts selectable file extensions in a forwarded file dialog.
type RemoteDialogFilter struct {
	Name       string
	Extensions []string
}

// RemoteDialogRequest describes a native modal file or message dialog forwarded to a viewer.
type RemoteDialogRequest struct {
	Kind        RemoteDialogKind
	Title       string
	Directory   string
	FileName    string
	Filters     []RemoteDialogFilter
	MessageKind RemoteDialogMessageKind
	Detail      string
	Buttons     []string
}

// RemoteDialogResult is the viewer's answer to ShowRemoteDialog.
type RemoteDialogResult struct {
	Status RemoteDialogStatus
	Paths  []string
	Button int
	Error  string
}

// RemoteDialogsSupported reports whether the connected remote viewer supports forwarded
// window-owned native dialogs (protocol v9 or later).
func RemoteDialogsSupported() bool {
	return ui.Get().RemoteRichSupported()
}

// ShowRemoteDialog asks the connected remote viewer to present a native modal dialog owned by w
// (or unowned / main window fallback when w is nil) and blocks until it closes.
func ShowRemoteDialog(w *Window, req RemoteDialogRequest) (RemoteDialogResult, error) {
	var aw ui.AppWindow
	if w != nil {
		aw = w.ui
	}
	var filters []ui.RemoteDialogFilter
	if len(req.Filters) > 0 {
		filters = make([]ui.RemoteDialogFilter, len(req.Filters))
		for i, f := range req.Filters {
			filters[i] = ui.RemoteDialogFilter{
				Name:       f.Name,
				Extensions: f.Extensions,
			}
		}
	}
	res, err := ui.Get().ShowRemoteDialog(aw, ui.RemoteDialogRequest{
		Kind:        req.Kind,
		Title:       req.Title,
		Directory:   req.Directory,
		FileName:    req.FileName,
		Filters:     filters,
		MessageKind: req.MessageKind,
		Detail:      req.Detail,
		Buttons:     req.Buttons,
	})
	if err != nil {
		return RemoteDialogResult{}, err
	}
	return RemoteDialogResult{
		Status: res.Status,
		Paths:  res.Paths,
		Button: res.Button,
		Error:  res.Error,
	}, nil
}

// RemoteFileDragStatus describes the start outcome of StartRemoteFileDrag.
type RemoteFileDragStatus = uint8

const (
	RemoteFileDragOK          RemoteFileDragStatus = remote.FileDragOK
	RemoteFileDragNoGesture   RemoteFileDragStatus = remote.FileDragNoGesture
	RemoteFileDragInProgress  RemoteFileDragStatus = remote.FileDragInProgress
	RemoteFileDragUnsupported RemoteFileDragStatus = remote.FileDragUnsupported
	RemoteFileDragError       RemoteFileDragStatus = remote.FileDragError
)

// RemoteFileDragSupported reports whether the connected remote viewer supports forwarded
// outbound native file drags (protocol v9 or later).
func RemoteFileDragSupported() bool {
	return ui.Get().RemoteRichSupported()
}

// StartRemoteFileDrag asks the connected remote viewer to begin an OS-native outbound copy-only
// file drag from w. If it returns (RemoteFileDragOK, nil), onEnd is called once on the app's
// event loop when the OS drag completes (or with dropped=false if the viewer disconnects).
func StartRemoteFileDrag(w *Window, paths []string, iconPNG []byte, onEnd func(dropped bool)) (RemoteFileDragStatus, error) {
	var aw ui.AppWindow
	if w != nil {
		aw = w.ui
	}
	return ui.Get().StartRemoteFileDrag(aw, paths, iconPNG, onEnd)
}

// RemoteSemanticsSupported reports whether the connected remote viewer supports accessibility
// tree and action bridging (protocol v9 or later).
func RemoteSemanticsSupported() bool {
	return ui.Get().RemoteRichSupported()
}

// SetRemoteSemantics sends an opaque encoded accessibility tree snapshot for w to the remote
// viewer. It does nothing when not connected to a viewer supporting v9 semantics.
func SetRemoteSemantics(w *Window, data []byte) {
	var aw ui.AppWindow
	if w != nil {
		aw = w.ui
	}
	ui.Get().SetRemoteSemantics(aw, data)
}

// SetRemoteSemanticsHandler registers per-window callbacks for SemanticsWanted and PerformAction
// messages from the remote viewer. Passing nil for both unregisters the window's callbacks.
func SetRemoteSemanticsHandler(w *Window, onWanted func(active bool), onAction func(data []byte)) {
	var aw ui.AppWindow
	if w != nil {
		aw = w.ui
	}
	ui.Get().SetRemoteSemanticsHandler(aw, onWanted, onAction)
}
