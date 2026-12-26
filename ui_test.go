//go:build !nogui

package main

import (
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

type queuedApp struct {
	fyne.App
	driver fyne.Driver
}

func (a queuedApp) Driver() fyne.Driver { return a.driver }

type queuedDriver struct {
	fyne.Driver
	next func()
}

func (d *queuedDriver) DoFromGoroutine(fn func(), _ bool) { d.next = fn }

func TestRefreshUsesCurrentConnection(t *testing.T) {
	a := test.NewApp()
	u := newWindow(a)
	defer u.window.Close()
	ds := &DeviceState{}
	ds.setDevice(nil)
	ds.addSample(time.Now(), 22.5, 37, true)
	u.render(ds.snapshot())
	if u.tempText.Text != "22.5°C" || u.humidityText.Text != "37.0%" || !u.humidityText.Visible() {
		t.Fatal("expected current temperature and humidity")
	}

	// Queue a refresh while connected and run it only after unplugging.
	driver := &queuedDriver{Driver: a.Driver()}
	fyne.SetCurrentApp(queuedApp{App: a, driver: driver})
	u.Refresh(ds)
	fyne.SetCurrentApp(a)
	ds.clearDevice(disconnected)
	if driver.next == nil {
		t.Fatal("no refresh scheduled")
	}
	driver.next()
	if u.tempText.Text != "Устройство отключено!" || u.humidityText.Visible() {
		t.Fatal("stale measurement was displayed after disconnect")
	}

	ds.setDevice(nil)
	u.render(ds.snapshot())
	if u.tempText.Text != "Ожидание данных..." || u.humidityText.Visible() {
		t.Fatal("old readings remained after reconnect")
	}
	ds.addSample(time.Now(), 23, 0, false)
	u.render(ds.snapshot())
	if u.tempText.Text != "23.0°C" || u.humidityText.Visible() {
		t.Fatal("wrong reading for temperature-only sensor")
	}
	ds.clearDevice(connectionLost)
	u.render(ds.snapshot())
	if u.tempText.Text != "Потеряна связь!" || u.humidityText.Text != "Поиск..." {
		t.Fatal("missing timeout message")
	}
}

func TestWindowReportsLogFailure(t *testing.T) {
	previous := log.Writer()
	defer log.SetOutput(previous)
	out := &logOutput{file: io.Discard, stdout: io.Discard, stderr: io.Discard}
	log.SetOutput(out)
	u := newWindow(test.NewApp())
	defer u.window.Close()
	log.SetOutput(io.Discard)
	out.failed.Store(true)
	u.render(deviceView{})
	if !strings.Contains(u.window.Title(), "ошибка записи лога") {
		t.Fatal("no file failure indicator in GUI")
	}
	out.failed.Store(false)
	u.render(deviceView{})
	if u.window.Title() != windowTitle {
		t.Fatal("error indicator remained after recovery")
	}
}
