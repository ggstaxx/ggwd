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

package viewer_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ggstaxx/ggwd/internal/file"
	"github.com/ggstaxx/ggwd/remote/viewer"
)

func TestPathsUsesGivenPathsForMultiDirectoryDrop(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	f1 := filepath.Join(dir, "a.txt")
	f2 := filepath.Join(sub, "b.txt")
	if err := os.WriteFile(f1, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	vfs, err := file.NewVirtualFS([]string{f1, f2})
	if err != nil {
		t.Fatal(err)
	}
	got := viewer.Paths(vfs)
	want := []string{f1, f2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Paths(multi-dir VirtualFS) = %v, want %v", got, want)
	}
}
