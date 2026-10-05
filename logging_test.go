package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
	cwd := t.TempDir()
	t.Chdir(cwd)

	for _, tt := range []struct {
		name string
		gui  bool
		dir  string
		want string
	}{
		{"GUI default", true, "", filepath.Join(home, "odtemp-logger", "logs")},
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
