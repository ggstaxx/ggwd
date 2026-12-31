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

//go:build unix && !ios && !android

package remote

import (
	"errors"
	"os"
	"runtime"
	"syscall"
)

const maxPendingFDs = 64

// sendSharedMemory sends the start of sm's frame b with sm's file as an SCM_RIGHTS control
// message, and returns the rest of b.
func (c *Conn) sendSharedMemory(b []byte, sm *SharedMemory) ([]byte, error) {
	if sm.File == nil {
		return nil, errors.New("remote: a SharedMemory without its file")
	}
	n, oobn, err := c.c.WriteMsgUnix(b, syscall.UnixRights(int(sm.File.Fd())), nil)
	runtime.KeepAlive(sm.File)
	if err != nil {
		return nil, err
	}
	if oobn == 0 {
		return nil, errors.New("remote: the shared memory's file did not go")
	}
	return b[n:], nil
}

// receivedSharedMemory gives sm the file that came with it.
func (c *Conn) receivedSharedMemory(sm *SharedMemory) error {
	c.fdsM.Lock()
	if len(c.fds) == 0 {
		c.fdsM.Unlock()
		return errors.New("remote: a SharedMemory came without its file")
	}
	fd := c.fds[0]
	c.fds = c.fds[1:]
	c.fdsM.Unlock()
	sm.File = os.NewFile(uintptr(fd), "ggwd-remote-shm")
	return nil
}

// readMsg reads into b, keeping the files that come with it.
func (c *Conn) readMsg(b []byte) (int, error) {
	if len(c.oob) == 0 {
		c.oob = make([]byte, syscall.CmsgSpace(4*4))
	}
	n, oobn, flags, _, err := c.c.ReadMsgUnix(b, c.oob)
	if err != nil {
		return 0, err
	}
	var received []int
	if oobn > 0 {
		msgs, parseErr := syscall.ParseSocketControlMessage(c.oob[:oobn])
		if parseErr != nil {
			return 0, parseErr
		}
		for _, msg := range msgs {
			if msg.Header.Level != syscall.SOL_SOCKET || msg.Header.Type != syscall.SCM_RIGHTS {
				continue
			}
			fds, fdErr := syscall.ParseUnixRights(&msg)
			if fdErr != nil {
				for _, fd := range received {
					_ = syscall.Close(fd)
				}
				return 0, fdErr
			}
			for _, fd := range fds {
				syscall.CloseOnExec(fd)
				received = append(received, fd)
			}
		}
	}
	if flags&syscall.MSG_CTRUNC != 0 {
		for _, fd := range received {
			_ = syscall.Close(fd)
		}
		return 0, errors.New("remote: control message truncated")
	}
	if len(received) > 0 {
		c.fdsM.Lock()
		if c.closed || len(c.fds)+len(received) > maxPendingFDs {
			closed := c.closed
			c.fdsM.Unlock()
			for _, fd := range received {
				_ = syscall.Close(fd)
			}
			if closed {
				return 0, errors.New("remote: the connection closed")
			}
			return 0, errors.New("remote: too many pending shared memory files")
		}
		c.fds = append(c.fds, received...)
		c.fdsM.Unlock()
	}
	return n, nil
}

func (c *Conn) closeFiles() {
	c.fdsM.Lock()
	c.closed = true
	fds := c.fds
	c.fds = nil
	c.fdsM.Unlock()
	for _, fd := range fds {
		_ = syscall.Close(fd)
	}
}
