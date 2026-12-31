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

package hook

import (
	"errors"
	"testing"
)

func TestBeforeUpdateHookReentrantAppend(t *testing.T) {
	m.Lock()
	orig := onBeforeUpdateHooks
	onBeforeUpdateHooks = nil
	m.Unlock()
	t.Cleanup(func() {
		m.Lock()
		onBeforeUpdateHooks = orig
		m.Unlock()
	})

	var ranInner bool
	var added bool
	AppendHookOnBeforeUpdate(func() error {
		if !added {
			added = true
			AppendHookOnBeforeUpdate(func() error {
				ranInner = true
				return nil
			})
		}
		return nil
	})

	if err := RunBeforeUpdateHooks(); err != nil {
		t.Fatalf("first RunBeforeUpdateHooks: %v", err)
	}
	if ranInner {
		t.Error("inner hook should not run until next tick snapshot")
	}
	if err := RunBeforeUpdateHooks(); err != nil {
		t.Fatalf("second RunBeforeUpdateHooks: %v", err)
	}
	if !ranInner {
		t.Error("inner hook did not run on second tick")
	}
}

func TestAudioSuspendFailureDoesNotLatchState(t *testing.T) {
	m.Lock()
	origSusp, origOnSusp, origOnRes := audioSuspended, onSuspendAudio, onResumeAudio
	audioSuspended = false
	onSuspendAudio = nil
	onResumeAudio = nil
	m.Unlock()
	t.Cleanup(func() {
		m.Lock()
		audioSuspended, onSuspendAudio, onResumeAudio = origSusp, origOnSusp, origOnRes
		m.Unlock()
	})

	failErr := errors.New("suspend failed")
	attempts := 0
	OnSuspendAudio(func() error {
		attempts++
		if attempts == 1 {
			return failErr
		}
		return nil
	})

	if err := SuspendAudio(); !errors.Is(err, failErr) {
		t.Fatalf("first SuspendAudio = %v, want %v", err, failErr)
	}
	if err := SuspendAudio(); err != nil {
		t.Fatalf("second SuspendAudio = %v, want nil", err)
	}
	if attempts != 2 {
		t.Fatalf("suspend attempts = %d, want 2", attempts)
	}
}
