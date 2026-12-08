//go:build !windows && !js && !android && !ios

package main

type singleInstanceLock interface {
	Release()
}

type noopSingleInstance struct{}

func (noopSingleInstance) Release() {}

func acquireSingleInstance(windowTitle string) (singleInstanceLock, bool) {
	return noopSingleInstance{}, false
}
