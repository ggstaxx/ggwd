// Copyright 2018 The Ebiten Authors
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
	"sync"
)

var m sync.Mutex

var onBeforeUpdateHooks []func() error

// AppendHookOnBeforeUpdate appends a hook function that is run before the main update function every
// tick.
func AppendHookOnBeforeUpdate(f func() error) {
	m.Lock()
	onBeforeUpdateHooks = append(onBeforeUpdateHooks, f)
	m.Unlock()
}

func RunBeforeUpdateHooks() error {
	m.Lock()
	if len(onBeforeUpdateHooks) == 0 {
		m.Unlock()
		return nil
	}
	hooks := append([]func() error(nil), onBeforeUpdateHooks...)
	m.Unlock()

	for _, f := range hooks {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

var onBeforeUpdateWithVMGuestInfoHooks []func(vmGuest bool) error

// AppendHookOnBeforeUpdateWithVMGuestInfo appends a hook function that runs before the main update
// function every tick, the same as [AppendHookOnBeforeUpdate], but is passed whether the process is
// running as a virtualization guest.
func AppendHookOnBeforeUpdateWithVMGuestInfo(f func(vmGuest bool) error) {
	m.Lock()
	defer m.Unlock()
	onBeforeUpdateWithVMGuestInfoHooks = append(onBeforeUpdateWithVMGuestInfoHooks, f)
}

func RunBeforeUpdateHooksWithVMGuestInfo(vmGuest bool) error {
	m.Lock()
	if len(onBeforeUpdateWithVMGuestInfoHooks) == 0 {
		m.Unlock()
		return nil
	}
	hooks := append([]func(bool) error(nil), onBeforeUpdateWithVMGuestInfoHooks...)
	m.Unlock()

	for _, f := range hooks {
		if err := f(vmGuest); err != nil {
			return err
		}
	}
	return nil
}

var (
	audioSuspended bool
	onSuspendAudio func() error
	onResumeAudio  func() error
)

func OnSuspendAudio(f func() error) {
	m.Lock()
	onSuspendAudio = f
	m.Unlock()
}

func OnResumeAudio(f func() error) {
	m.Lock()
	onResumeAudio = f
	m.Unlock()
}

func SuspendAudio() error {
	m.Lock()
	if audioSuspended {
		m.Unlock()
		return nil
	}
	fn := onSuspendAudio
	m.Unlock()

	if fn != nil {
		if err := fn(); err != nil {
			return err
		}
	}
	m.Lock()
	audioSuspended = true
	m.Unlock()
	return nil
}

func ResumeAudio() error {
	m.Lock()
	if !audioSuspended {
		m.Unlock()
		return nil
	}
	fn := onResumeAudio
	m.Unlock()

	if fn != nil {
		if err := fn(); err != nil {
			return err
		}
	}
	m.Lock()
	audioSuspended = false
	m.Unlock()
	return nil
}
