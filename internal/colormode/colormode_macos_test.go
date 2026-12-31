//go:build darwin && !ios

package colormode

import (
	"sync"
	"testing"
)

func TestSystemColorModeOnThreadConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				mode := systemColorModeOnThread()
				if mode != Light && mode != Dark {
					t.Errorf("unexpected color mode: %v", mode)
					return
				}
			}
		})
	}
	wg.Wait()
}
