package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

func guiLogDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "odtemp-logger", "logs"), nil
		}
	case "darwin":
		// Use Library/Logs under the user's home directory below.
	default:
		if dir := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "odtemp-logger", "logs"), nil
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("не удалось определить домашнюю директорию: %w", err)
	}
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(home, "AppData", "Local", "odtemp-logger", "logs"), nil
	case "darwin":
		return filepath.Join(home, "Library", "Logs", "odtemp-logger"), nil
	default:
		return filepath.Join(home, ".local", "state", "odtemp-logger", "logs"), nil
	}
}

// Measurement lines carry their own timestamp and share this writer with log.Printf.
type logOutput struct {
	mu                   sync.Mutex
	file, stdout, stderr io.Writer
	failed               atomic.Bool
}

func (out *logOutput) Write(p []byte) (int, error) {
	out.mu.Lock()
	defer out.mu.Unlock()

	n, err := out.file.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	wasFailed := out.failed.Swap(err != nil)
	// A Windows GUI process may have no console. A file error must not
	// suppress console output either.
	_, _ = out.stdout.Write(p)
	if err != nil && !wasFailed {
		fmt.Fprintf(out.stderr, "Ошибка записи лога: %v\n", err)
	}
	return n, err
}

func configureLogging(dir string, guiMode bool, stdout io.Writer) (*os.File, error) {
	if dir == "" && guiMode {
		var err error
		dir, err = guiLogDir()
		if err != nil {
			return nil, err
		}
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("создание директории лога: %w", err)
		}
	}

	name := fmt.Sprintf("odtemp_%s.log", time.Now().Format("02.01.2006_15.04.05"))
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("открытие файла лога: %w", err)
	}

	log.SetOutput(&logOutput{file: file, stdout: stdout, stderr: os.Stderr})
	return file, nil
}

func logSensorSample(sample SensorSample) {
	stamp := sample.At.Format("2006/01/02 15:04:05.000")
	if sample.HasHumidity {
		fmt.Fprintf(log.Writer(), "%s Температура: %.2f°C; Влажность: %.2f%%\n", stamp, sample.Temperature, sample.Humidity)
	} else {
		fmt.Fprintf(log.Writer(), "%s Температура: %.2f°C\n", stamp, sample.Temperature)
	}
}
