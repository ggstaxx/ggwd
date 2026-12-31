// Copyright 2023 The Ebitengine Authors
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

package file

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"sync"
	"syscall/js"
	"time"
)

type FileEntryFS struct {
	rootEntries []js.Value
}

func NewFileEntryFS(rootEntries []js.Value) (*FileEntryFS, error) {
	// Check all the full paths are the same.
	var fullpath string
	for _, ent := range rootEntries {
		if fullpath == "" {
			fullpath = ent.Get("fullPath").String()
			continue
		}
		if fullpath != ent.Get("fullPath").String() {
			return nil, errors.New("file: all the full paths must be the same")
		}
	}
	return &FileEntryFS{
		rootEntries: rootEntries,
	}, nil
}

func (f *FileEntryFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{
			Op:   "open",
			Path: name,
			Err:  fs.ErrNotExist,
		}
	}

	if name == "." {
		var dirName string
		for _, ent := range f.rootEntries {
			if dirName == "" {
				dirName = ent.Get("name").String()
				continue
			}
			if dirName != ent.Get("name").String() {
				return nil, &fs.PathError{
					Op:   "open",
					Path: name,
					Err:  errors.New("invalid directory"),
				}
			}
		}
		if dirName == "" {
			dirName = "."
		}
		return &dir{
			name:       dirName,
			dirEntries: f.rootEntries,
		}, nil
	}

	for _, ent := range f.rootEntries {
		if f, err, ok := openFromRootEntry(ent, name); ok {
			return f, err
		}
	}

	return nil, &fs.PathError{
		Op:   "open",
		Path: name,
		Err:  fs.ErrNotExist,
	}
}

func openFromRootEntry(ent js.Value, name string) (fs.File, error, bool) {
	var chEntry chan js.Value
	cbSuccess := js.FuncOf(func(this js.Value, args []js.Value) any {
		chEntry <- args[0]
		close(chEntry)
		return nil
	})
	defer cbSuccess.Release()

	cbFailure := js.FuncOf(func(this js.Value, args []js.Value) any {
		close(chEntry)
		return nil
	})
	defer cbFailure.Release()

	chEntry = make(chan js.Value, 1)
	ent.Call("getFile", name, nil, cbSuccess, cbFailure)
	if entry := <-chEntry; entry.Truthy() {
		return &file{entry: entry}, nil, true
	}

	chEntry = make(chan js.Value, 1)
	ent.Call("getDirectory", name, nil, cbSuccess, cbFailure)
	if entry := <-chEntry; entry.Truthy() {
		return &dir{
			name:       entry.Get("name").String(),
			dirEntries: []js.Value{entry},
		}, nil, true
	}
	return nil, nil, false
}

func (f *FileEntryFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{
			Op:   "readdir",
			Path: name,
			Err:  fs.ErrNotExist,
		}
	}

	ent, err := f.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = ent.Close()
	}()
	d, ok := ent.(*dir)
	if !ok {
		return nil, &fs.PathError{
			Op:   "readdir",
			Path: name,
			Err:  fs.ErrInvalid,
		}
	}
	return d.ReadDir(-1)
}

func (f *FileEntryFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{
			Op:   "readfile",
			Path: name,
			Err:  fs.ErrNotExist,
		}
	}

	ent, err := f.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = ent.Close()
	}()
	fl, ok := ent.(*file)
	if !ok {
		return nil, &fs.PathError{
			Op:   "readfile",
			Path: name,
			Err:  fs.ErrInvalid,
		}
	}
	return fl.readAll()
}

type file struct {
	entry      js.Value
	file       js.Value
	offset     int64
	uint8Array js.Value

	// mu guards the lazily fetched values and the offset. It is held even while a helper waits for
	// a JavaScript callback: the callbacks run on the syscall/js callback goroutine and never take
	// mu, so waiting under it cannot deadlock, and it is what makes a concurrent caller reuse the
	// fetched value instead of fetching it again.
	mu sync.Mutex
}

func getFile(entry js.Value) (js.Value, error) {
	ch := make(chan js.Value, 1)
	chErr := make(chan js.Value, 1)
	cb := js.FuncOf(func(this js.Value, args []js.Value) any {
		ch <- args[0]
		return nil
	})
	defer cb.Release()
	errCb := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) > 0 {
			chErr <- args[0]
		} else {
			chErr <- js.ValueOf("file error")
		}
		return nil
	})
	defer errCb.Release()

	entry.Call("file", cb, errCb)
	select {
	case v := <-ch:
		return v, nil
	case err := <-chErr:
		return js.Value{}, fmt.Errorf("file: %s", err.Call("toString").String())
	}
}

// ensureFileLocked returns the JS File of the entry.
//
// The caller must hold f.mu.
func (f *file) ensureFileLocked() (js.Value, error) {
	if f.file.Truthy() {
		return f.file, nil
	}
	fl, err := getFile(f.entry)
	if err != nil {
		return js.Value{}, err
	}
	f.file = fl
	return f.file, nil
}

func (f *file) Stat() (fs.FileInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	fl, err := f.ensureFileLocked()
	if err != nil {
		return nil, err
	}
	return &fileInfo{
		name: f.entry.Get("name").String(),
		file: fl,
	}, nil
}

// ensureUint8ArrayLocked returns the contents of the file as a Uint8Array.
//
// The caller must hold f.mu.
func (f *file) ensureUint8ArrayLocked() (js.Value, error) {
	if f.uint8Array.Truthy() {
		return f.uint8Array, nil
	}

	fl, err := f.ensureFileLocked()
	if err != nil {
		return js.Value{}, err
	}

	chArrayBuffer := make(chan js.Value, 1)
	cbThen := js.FuncOf(func(this js.Value, args []js.Value) any {
		chArrayBuffer <- args[0]
		return nil
	})
	defer cbThen.Release()

	chError := make(chan js.Value, 1)
	cbCatch := js.FuncOf(func(this js.Value, args []js.Value) any {
		chError <- args[0]
		return nil
	})
	defer cbCatch.Release()

	fl.Call("arrayBuffer").Call("then", cbThen).Call("catch", cbCatch)
	select {
	case ab := <-chArrayBuffer:
		f.uint8Array = js.Global().Get("Uint8Array").New(ab)
	case err := <-chError:
		return js.Value{}, fmt.Errorf("%s", err.Call("toString").String())
	}

	return f.uint8Array, nil
}

func (f *file) Read(buf []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	uint8Array, err := f.ensureUint8ArrayLocked()
	if err != nil {
		return 0, err
	}

	size := int64(uint8Array.Get("byteLength").Float())
	if f.offset >= size {
		return 0, io.EOF
	}

	if len(buf) == 0 {
		return 0, nil
	}

	slice := uint8Array.Call("subarray", f.offset, f.offset+int64(len(buf)))
	n := slice.Get("byteLength").Int()
	js.CopyBytesToGo(buf[:n], slice)
	f.offset += int64(n)
	if f.offset >= size {
		return n, io.EOF
	}
	return n, nil
}

func (f *file) readAll() ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	uint8Array, err := f.ensureUint8ArrayLocked()
	if err != nil {
		return nil, err
	}

	size := int64(uint8Array.Get("byteLength").Float())
	if f.offset >= size {
		return nil, nil
	}

	slice := uint8Array.Call("subarray", f.offset)
	bs := make([]byte, size-f.offset)
	js.CopyBytesToGo(bs, slice)
	f.offset = size
	return bs, nil
}

func (f *file) Close() error {
	return nil
}

type dir struct {
	name        string
	dirEntries  []js.Value
	fileEntries []js.Value
	offset      int
	mu          sync.Mutex
}

func (d *dir) Stat() (fs.FileInfo, error) {
	return &fileInfo{
		name: d.name,
	}, nil
}

func (d *dir) Read(buf []byte) (int, error) {
	return 0, &fs.PathError{
		Op:   "read",
		Path: d.name,
		Err:  errors.New("is a directory"),
	}
}

func (d *dir) Close() error {
	return nil
}

func (d *dir) ReadDir(count int) ([]fs.DirEntry, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.fileEntries == nil {
		// The callbacks below run on another goroutine. fileEntries is published to d only after
		// the channel is closed, so that d's fields are written by this goroutine alone.
		fileEntries := []js.Value{}
		names := map[string]struct{}{}
		for _, dirEntry := range d.dirEntries {
			entries, err := readDirectoryEntry(dirEntry, names)
			if err != nil {
				return nil, err
			}
			fileEntries = append(fileEntries, entries...)
		}
		slices.SortFunc(fileEntries, func(a, b js.Value) int {
			return cmp.Compare(a.Get("name").String(), b.Get("name").String())
		})
		d.fileEntries = fileEntries
	}

	n := len(d.fileEntries) - d.offset

	if n == 0 {
		if count <= 0 {
			return nil, nil
		}
		return nil, io.EOF
	}

	if count > 0 && n > count {
		n = count
	}

	ents := make([]fs.DirEntry, n)
	for i := range ents {
		entry := d.fileEntries[d.offset+i]
		fi := &fileInfo{
			name: entry.Get("name").String(),
		}
		if entry.Get("isFile").Bool() {
			fl, err := getFile(entry)
			if err != nil {
				if count <= 0 {
					return ents[:i], err
				}
				return nil, err
			}
			fi.file = fl
		}
		ents[i] = fs.FileInfoToDirEntry(fi)
	}
	d.offset += n

	return ents, nil
}

func readDirectoryEntry(dirEntry js.Value, names map[string]struct{}) ([]js.Value, error) {
	var fileEntries []js.Value
	ch := make(chan error, 1)
	var rec js.Func
	cb := js.FuncOf(func(this js.Value, args []js.Value) any {
		entries := args[0]
		if entries.Length() == 0 {
			ch <- nil
			return nil
		}
		for i := 0; i < entries.Length(); i++ {
			ent := entries.Index(i)
			name := ent.Get("name").String()
			// A name can be empty when this directory is a root directory.
			if name == "" {
				continue
			}
			// Avoid entry duplications. Entry duplications happen when multiple files are dropped on Chrome.
			if _, ok := names[name]; ok {
				continue
			}
			if !ent.Get("isFile").Bool() && !ent.Get("isDirectory").Bool() {
				continue
			}
			fileEntries = append(fileEntries, ent)
			names[name] = struct{}{}
		}
		rec.Value.Call("call")
		return nil
	})
	defer cb.Release()

	errCb := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) > 0 {
			ch <- fmt.Errorf("file: %s", args[0].Call("toString").String())
		} else {
			ch <- errors.New("file: readEntries failed")
		}
		return nil
	})
	defer errCb.Release()

	reader := dirEntry.Call("createReader")
	rec = js.FuncOf(func(this js.Value, args []js.Value) any {
		reader.Call("readEntries", cb, errCb)
		return nil
	})
	defer rec.Release()

	rec.Value.Call("call")
	if err := <-ch; err != nil {
		return nil, err
	}
	return fileEntries, nil
}

type fileInfo struct {
	name string
	file js.Value
}

func (f *fileInfo) Name() string {
	return f.name
}

func (f *fileInfo) Size() int64 {
	if !f.file.Truthy() {
		return 0
	}
	return int64(f.file.Get("size").Float())
}

func (f *fileInfo) Mode() fs.FileMode {
	if !f.file.Truthy() {
		return 0555 | fs.ModeDir
	}
	return 0444
}

func (f *fileInfo) ModTime() time.Time {
	if !f.file.Truthy() {
		return time.Time{}
	}
	return time.UnixMilli(int64(f.file.Get("lastModified").Float()))
}

func (f *fileInfo) IsDir() bool {
	if !f.file.Truthy() {
		return true
	}
	return false
}

func (f *fileInfo) Sys() any {
	return nil
}
