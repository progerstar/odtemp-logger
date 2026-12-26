package main

import (
	"bytes"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLoggingWithUnavailableStdout(t *testing.T) {
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })

	stdout, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	stdout.Close()

	file, err := configureLogging(t.TempDir(), true, stdout)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	log.Print("first measurement")
	log.Print("second measurement")

	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"first measurement", "second measurement"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("log is missing %q: %s", want, data)
		}
	}
}

func TestLoggingDirectories(t *testing.T) {
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })
	home := t.TempDir()
	homeEnv := "HOME"
	if runtime.GOOS == "windows" {
		homeEnv = "USERPROFILE"
	}
	t.Setenv(homeEnv, home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("LOCALAPPDATA", "")
	// A user may have unpacked the executable itself into the home directory.
	if err := os.WriteFile(filepath.Join(home, "odtemp-logger"), []byte("binary"), 0755); err != nil {
		t.Fatal(err)
	}
	defaultDir := filepath.Join(home, ".local", "state", "odtemp-logger", "logs")
	switch runtime.GOOS {
	case "windows":
		defaultDir = filepath.Join(home, "AppData", "Local", "odtemp-logger", "logs")
	case "darwin":
		defaultDir = filepath.Join(home, "Library", "Logs", "odtemp-logger")
	}
	cwd := t.TempDir()
	t.Chdir(cwd)

	for _, tt := range []struct {
		name string
		gui  bool
		dir  string
		want string
	}{
		{"GUI default", true, "", defaultDir},
		{"CLI default", false, "", cwd},
		{"GUI override", true, "custom", filepath.Join(cwd, "custom")},
		{"CLI override", false, "nested/logs", filepath.Join(cwd, "nested", "logs")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			file, err := configureLogging(tt.dir, tt.gui, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			got, err := filepath.Abs(filepath.Dir(file.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("log directory = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGUILogDirHonorsStateHome(t *testing.T) {
	dir := t.TempDir()
	switch runtime.GOOS {
	case "darwin":
		t.Skip("macOS uses Library/Logs")
	case "windows":
		t.Setenv("LOCALAPPDATA", dir)
	default:
		t.Setenv("XDG_STATE_HOME", dir)
	}
	got, err := guiLogDir()
	if err != nil || got != filepath.Join(dir, "odtemp-logger", "logs") {
		t.Fatalf("guiLogDir() = %q, %v", got, err)
	}
}

func TestLogFileFailureDoesNotSilenceConsole(t *testing.T) {
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })
	var console, warnings bytes.Buffer
	file, err := configureLogging(t.TempDir(), false, &console)
	if err != nil {
		t.Fatal(err)
	}
	out := log.Writer().(*logOutput)
	out.stderr = &warnings
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	log.Print("first")
	logSensorSample(SensorSample{At: time.Now(), Temperature: 23.75})
	if !strings.Contains(console.String(), "first") || !strings.Contains(console.String(), "23.75") {
		t.Fatalf("missing console entries: %q", console.String())
	}
	if !out.failed.Load() || strings.Count(warnings.String(), "Ошибка записи лога") != 1 {
		t.Fatalf("expected one warning per failure: %q", warnings.String())
	}
	out.file = io.Discard
	log.Print("recovered")
	if out.failed.Load() {
		t.Fatal("file error indicator remained after recovery")
	}
}

func TestLogUsesMeasurementTime(t *testing.T) {
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })
	var console bytes.Buffer
	log.SetOutput(&console)
	at := time.Date(2026, 8, 11, 12, 34, 56, 123456789, time.UTC)
	logSensorSample(SensorSample{At: at, Temperature: -2})
	logSensorSample(SensorSample{At: at.Add(200 * time.Millisecond), Temperature: 1, Humidity: 42, HasHumidity: true})
	want := "2026/08/11 12:34:56.123 Температура: -2.00°C\n" +
		"2026/08/11 12:34:56.323 Температура: 1.00°C; Влажность: 42.00%\n"
	if got := console.String(); got != want {
		t.Fatalf("measurement lines = %q, want %q", got, want)
	}
}
