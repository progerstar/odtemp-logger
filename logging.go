package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

func configureLogging(dir string, guiMode bool, stdout io.Writer) (*os.File, error) {
	if dir == "" && guiMode {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("не удалось определить домашнюю директорию: %w", err)
		}
		dir = filepath.Join(home, "odtemp-logger", "logs")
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

	// GUI applications may have no valid stdout (notably on Windows).
	// MultiWriter stops on the first error, so persist each entry first.
	log.SetOutput(io.MultiWriter(file, stdout))
	return file, nil
}
