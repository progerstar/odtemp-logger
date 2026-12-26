//go:build nogui

package main

import "errors"

const guiSupported = false

type UI struct{}

func NewUI() (*UI, error) {
	return nil, errors.New("приложение собрано без GUI (build tag nogui)")
}

func (u *UI) SetOnClosed(callback func()) {}
func (u *UI) Refresh(ds *DeviceState)     {}
func (u *UI) Run()                        {}
