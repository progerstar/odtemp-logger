//go:build !nogui

package main

import (
	"fmt"
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
)

const guiSupported = true
const windowTitle = "Монитор ODTEMP-1"

type UI struct {
	app          fyne.App
	window       fyne.Window
	logOutput    *logOutput
	tempText     *canvas.Text
	humidityText *canvas.Text
}

func NewUI() (ui *UI, err error) {
	defer func() {
		if r := recover(); r != nil {
			ui = nil
			err = fmt.Errorf("не удалось инициализировать GUI: %v", r)
		}
	}()

	return newWindow(app.New()), nil
}

func newWindow(a fyne.App) *UI {
	w := a.NewWindow(windowTitle)
	output, _ := log.Writer().(*logOutput)

	tempText := canvas.NewText("Поиск устройства...", theme.ForegroundColor())
	tempText.TextSize = 36
	tempText.TextStyle = fyne.TextStyle{Bold: true}
	tempText.Alignment = fyne.TextAlignCenter

	humidityText := canvas.NewText("", theme.ForegroundColor())
	humidityText.TextSize = 44
	humidityText.TextStyle = fyne.TextStyle{Bold: true}
	humidityText.Alignment = fyne.TextAlignCenter
	humidityText.Hide()

	values := container.NewVBox(tempText, humidityText)
	content := container.New(layout.NewCenterLayout(), values)
	w.SetContent(content)
	w.Resize(fyne.NewSize(400, 300))
	w.Show()

	return &UI{
		app:          a,
		window:       w,
		logOutput:    output,
		tempText:     tempText,
		humidityText: humidityText,
	}
}

func (u *UI) SetOnClosed(callback func()) {
	u.window.SetOnClosed(callback)
}

// Read the current view on the UI thread, not when the refresh is queued.
func (u *UI) Refresh(ds *DeviceState) {
	fyne.Do(func() {
		u.render(ds.snapshot())
	})
}

func (u *UI) render(view deviceView) {
	title := windowTitle
	if u.logOutput != nil && u.logOutput.failed.Load() {
		title += " — ошибка записи лога"
	}
	if u.window.Title() != title {
		u.window.SetTitle(title)
	}

	u.tempText.TextSize = 36
	u.tempText.Color = theme.ForegroundColor()
	u.humidityText.Text = ""
	switch view.status {
	case searching:
		u.tempText.Text = "Поиск устройства..."
	case waiting:
		u.tempText.Text = "Ожидание данных..."
	case disconnected:
		u.tempText.Text = "Устройство отключено!"
		u.tempText.Color = theme.ErrorColor()
	case connectionLost:
		u.tempText.Text = "Потеряна связь!"
		u.tempText.Color = theme.ErrorColor()
		u.humidityText.Text = "Поиск..."
		u.humidityText.TextSize = 32
		u.humidityText.Color = theme.ErrorColor()
	case measuring:
		u.tempText.Text = fmt.Sprintf("%.1f°C", view.sample.Temperature)
		u.tempText.TextSize = 62
		if view.sample.HasHumidity {
			u.humidityText.Text = fmt.Sprintf("%.1f%%", view.sample.Humidity)
			u.humidityText.TextSize = 50
			u.humidityText.Color = theme.ForegroundColor()
		}
	}
	u.tempText.Refresh()
	if u.humidityText.Text == "" {
		u.humidityText.Hide()
	} else {
		u.humidityText.Show()
	}
	u.humidityText.Refresh()
}

func (u *UI) Run() {
	u.app.Run()
}
