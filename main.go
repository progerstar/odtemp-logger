package main

import (
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/sstallion/go-hid"
)

const (
	OD_VID     = 0x0483
	OD_IOT_PID = 0xA26A

	HID_DATA_REPORT_ID  = 1
	HID_EVENT_REPORT_ID = 2
	HID_FW_REPORT_ID    = 3
	HID_CMD_REPORT_ID   = 4
	HID_UUID_REPORT_ID  = 5
	HID_CMD_REPORT_SIZE = 7

	HID_CMD_RST_UAPP = 0xF0
	HID_CMD_RST_DFU  = 0xF1
	HID_CMD_RST_STM  = 0xFA
	VERSION          = "1.6.2"

	readTimeout      = time.Second
	missedReadLimit  = 9
	minDeviceDelayMs = 1
	minSamplePeriod  = time.Millisecond
)

type SensorSample struct {
	Temperature float64
	Humidity    float64
	HasHumidity bool
	At          time.Time
	Gen         uint64
}

type featureReportDevice interface {
	GetFeatureReport([]byte) (int, error)
	SendFeatureReport([]byte) (int, error)
}

func validateIntervalFeatureReportLength(length, capacity int) error {
	if length < 5 || length > capacity {
		return fmt.Errorf("некорректная длина feature report: %d", length)
	}
	return nil
}

func setDeviceInterval(dev featureReportDevice, newInterval uint32) error {
	featureBuf := make([]byte, 64)
	featureBuf[0] = HID_CMD_REPORT_ID

	reportLength, err := dev.GetFeatureReport(featureBuf)
	if err != nil {
		return fmt.Errorf("ошибка при чтении feature report: %w", err)
	}
	if err := validateIntervalFeatureReportLength(reportLength, len(featureBuf)); err != nil {
		return err
	}

	binary.LittleEndian.PutUint32(featureBuf[1:5], newInterval)

	_, err = dev.SendFeatureReport(featureBuf[:reportLength])
	if err != nil {
		return fmt.Errorf("ошибка при записи feature report: %w", err)
	}
	return nil
}

func getDeviceInterval(dev featureReportDevice) (uint32, error) {
	featureBuf := make([]byte, 64)
	featureBuf[0] = HID_CMD_REPORT_ID

	reportLength, err := dev.GetFeatureReport(featureBuf)
	if err != nil {
		return 0, fmt.Errorf("ошибка при чтении feature report: %w", err)
	}
	if err := validateIntervalFeatureReportLength(reportLength, len(featureBuf)); err != nil {
		return 0, err
	}

	interval := binary.LittleEndian.Uint32(featureBuf[1:5])
	return interval, nil
}

func validatePeriod(period float64) (time.Duration, error) {
	if math.IsNaN(period) || math.IsInf(period, 0) || period <= 0 {
		return 0, fmt.Errorf("period должен быть положительным числом")
	}

	const maxDurationSeconds = float64(1<<63-1) / float64(time.Second)
	if period > maxDurationSeconds {
		return 0, fmt.Errorf("period слишком большой")
	}

	duration := time.Duration(period * float64(time.Second))
	if duration < minSamplePeriod {
		return 0, fmt.Errorf("period должен быть не меньше %.3f секунды", minSamplePeriod.Seconds())
	}

	return duration, nil
}

func deviceIntervalMilliseconds(period float64) uint32 {
	intervalMs := uint32(period * 1000)
	if intervalMs == 0 {
		return minDeviceDelayMs
	}
	return intervalMs
}

func deviceSamplePeriod(logPeriod, cloudPeriod time.Duration, cloudEnabled bool) time.Duration {
	if cloudEnabled && cloudPeriod < logPeriod {
		return cloudPeriod
	}
	return logPeriod
}

func configureFastDeviceInterval(ds *DeviceState, period float64) {
	if period >= 2 {
		return
	}

	dev := ds.getDevice()
	if dev == nil {
		return
	}

	intervalMs := deviceIntervalMilliseconds(period)
	if err := setDeviceInterval(dev, intervalMs); err != nil {
		log.Println(err)
	}
	if interval, err := getDeviceInterval(dev); err == nil {
		log.Printf("Полученный интервал: %d ms\n", interval)
	}
}

func sendBootloaderCommand() error {
	dev, err := findAndOpenDevice()
	if err != nil {
		return err
	}

	// Формируем команду: Report ID + Command
	cmdBuf := make([]byte, HID_CMD_REPORT_SIZE)
	cmdBuf[0] = HID_CMD_REPORT_ID
	cmdBuf[1] = HID_CMD_RST_DFU

	_, err = dev.Write(cmdBuf)
	dev.Close()

	if err != nil {
		return fmt.Errorf("ошибка отправки команды: %w", err)
	}

	log.Println("Команда перехода в загрузчик отправлена")
	return nil
}

func findAndOpenDevice() (*hid.Device, error) {
	if err := hid.Init(); err != nil {
		return nil, fmt.Errorf("ошибка инициализации HID: %v", err)
	}

	var devices []*hid.DeviceInfo

	err := hid.Enumerate(OD_VID, OD_IOT_PID, func(info *hid.DeviceInfo) error {
		devices = append(devices, info)
		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("ошибка при перечислении устройств: %v", err)
	}

	if len(devices) == 0 {
		return nil, fmt.Errorf("устройства не найдены")
	}

	deviceInfo := devices[0]
	devicePath := deviceInfo.Path

	log.Printf("Найдено устройство по пути: %s\n", devicePath)
	log.Printf("Открываем устройство...\n")

	dev, err := hid.OpenPath(devicePath)
	if err != nil {
		return nil, fmt.Errorf("невозможно открыть устройство: %v", err)
	}

	return dev, nil
}

func processDataReport(data []byte) (float64, float64, bool, bool) {
	if len(data) < 2 {
		return 0, 0, false, false
	}

	rawTemp := int16(binary.LittleEndian.Uint16(data[:2]))
	temp := float64(rawTemp) / 100.0

	if len(data) >= 4 {
		rawHumidity := int16(binary.LittleEndian.Uint16(data[2:4]))
		return temp, float64(rawHumidity) / 100.0, true, true
	}

	return temp, 0, false, true
}

func searchDevice(ds *DeviceState, quit <-chan struct{}, silent bool) bool {
	for {
		select {
		case <-quit:
			return false
		default:
		}

		dev, err := findAndOpenDevice()
		if err == nil {
			select {
			case <-quit:
				dev.Close()
				return false
			default:
			}

			ds.setDevice(dev)
			log.Println("Устройство успешно открыто")
			return true
		}

		if !silent {
			log.Println(err)
			log.Println("Повторная попытка через 1 сек...")
		}

		select {
		case <-quit:
			return false
		case <-time.After(time.Second):
		}
	}
}

func main() {
	cliPtr := flag.Bool("cli", false, "запуск без GUI")
	pathPtr := flag.String("path", "", "переопределяет путь записи лога")
	silentPtr := flag.Bool("silent", false, "не писать лог")
	periodPtr := flag.Float64("period", 60, "период записи в секундах")
	cloudTokenPtr := flag.String("cloud-token", "", "write_token для записи показаний в cloud-lite (или env ODTEMP_CLOUD_TOKEN)")
	cloudPeriodPtr := flag.Float64("cloud-period", 60, "период записи показаний в cloud-lite в секундах (или env ODTEMP_CLOUD_PERIOD)")
	cloudURLPtr := flag.String("cloud-url", defaultCloudBaseURL, "base URL cloud-lite (или env ODTEMP_CLOUD_URL)")
	cloudDevicePtr := flag.String("cloud-device", defaultCloudDeviceID, "device_id для cloud-lite (или env ODTEMP_CLOUD_DEVICE)")
	bootloaderPtr := flag.Bool("bootloader", false, "перевести устройство в загрузчик и выйти")

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Использование %s:\n", os.Args[0])
		fmt.Fprintf(flag.CommandLine.Output(), "Версия: %s\n", VERSION)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *bootloaderPtr {
		if err := sendBootloaderCommand(); err != nil {
			log.Fatalf("Ошибка: %v", err)
		}
		return
	}

	period, err := validatePeriod(*periodPtr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		os.Exit(2)
	}

	setFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })

	cloudClient, cloudPeriod, err := configureCloud(CloudConfig{
		BaseURL:    *cloudURLPtr,
		DeviceID:   *cloudDevicePtr,
		WriteToken: *cloudTokenPtr,
	}, *cloudPeriodPtr, setFlags)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка cloud-настроек: %v\n", err)
		os.Exit(2)
	}

	devicePeriod := deviceSamplePeriod(period, cloudPeriod, cloudClient != nil)

	guiMode := !*cliPtr && guiSupported

	if *silentPtr {
		log.SetOutput(io.Discard)
	} else {
		logFile, err := configureLogging(*pathPtr, guiMode, os.Stdout)
		if err != nil {
			log.Fatalf("Ошибка настройки лога: %v", err)
		}
		defer logFile.Close()
	}

	log.Printf("Период записи: %s\n", period)
	if !*cliPtr && !guiSupported {
		log.Println("Сборка без GUI: работа в консольном режиме")
	}
	if cloudClient != nil {
		log.Printf("Cloud-lite запись включена: %s, период %s\n", cloudClient.endpoint, cloudPeriod)
		if cloudPeriod < defaultCloudTimeout {
			log.Printf("Предупреждение: cloud-period (%s) меньше таймаута запроса (%s), при недоступности сервера отправки могут не успевать\n", cloudPeriod, defaultCloudTimeout)
		}
	}

	runCtx, closeQuit := context.WithCancel(context.Background())
	defer closeQuit()
	quit := runCtx.Done()
	ds := &DeviceState{}
	var ui *UI
	if guiMode {
		var err error
		ui, err = NewUI()
		if err != nil {
			log.Printf("Ошибка создания UI: %v, переключение в CLI режим", err)
			showSystemDialog(
				"Монитор ODTEMP-1",
				"Не удалось запустить графический интерфейс.\nПриложение продолжит работу в консольном режиме.\n\nДля выхода нажмите Ctrl+C в терминале.",
			)
			guiMode = false
		} else {
			ui.SetOnClosed(closeQuit)
		}
	}

	var wg sync.WaitGroup
	var signals chan os.Signal
	if guiMode {
		wg.Go(func() {
			ticker := time.NewTicker(200 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					ui.Refresh(ds)
				case <-quit:
					return
				}
			}
		})
	} else {
		signals = make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	}

	// Keep the request context alive during the shutdown grace period.
	uploads, cancelUploads := context.WithCancel(context.Background())
	var recorders []*sampleRecorder
	if !*silentPtr {
		recorders = append(recorders, startPeriodicSampleRecorder(&wg, quit, ds, period, logSensorSample))
	}
	if cloudClient != nil {
		recorders = append(recorders, startPeriodicSampleRecorder(&wg, quit, ds, cloudPeriod, func(sample SensorSample) {
			if err := cloudClient.PostSampleWithTimeout(uploads, sample); err != nil {
				log.Printf("Ошибка записи в cloud-lite: %v\n", err)
			}
		}))
	}

	wg.Go(func() {
		if !searchDevice(ds, quit, *silentPtr) {
			return
		}

		log.Println("Запуск цикла чтения данных с устройства")
		time.Sleep(500 * time.Millisecond)
		configureFastDeviceInterval(ds, devicePeriod.Seconds())

		replyTimeout := missedReadLimit
		report := make([]byte, 64)

		reconnect := func() bool {
			if !searchDevice(ds, quit, *silentPtr) {
				return false
			}
			time.Sleep(500 * time.Millisecond)
			configureFastDeviceInterval(ds, devicePeriod.Seconds())
			replyTimeout = missedReadLimit
			return true
		}

		for {
			select {
			case <-quit:
				return
			default:
				dev := ds.getDevice()
				if dev == nil {
					time.Sleep(100 * time.Millisecond)
					continue
				}

				n, err := dev.ReadWithTimeout(report, readTimeout)
				if errors.Is(err, hid.ErrTimeout) {
					n = 0
				} else if err != nil {
					log.Printf("Ошибка чтения: %v\n", err)
					ds.clearDevice(disconnected)
					if reconnect() {
						continue
					}
					return
				}

				if n > 0 {
					data := report[:n]
					reportID := data[0]

					switch reportID {
					case HID_DATA_REPORT_ID:
						if len(data) < 3 {
							continue
						}
						temp, humidity, hasHumidity, ok := processDataReport(data[1:])
						if !ok {
							continue
						}

						sample := ds.addSample(time.Now(), temp, humidity, hasHumidity)
						for _, recorder := range recorders {
							recorder.offer(sample)
						}

					case HID_EVENT_REPORT_ID:

					case HID_FW_REPORT_ID:
						if len(data) > 2 {
							length := int(data[1])
							if 2+length <= len(data) {
								firmwareVersion := string(data[2 : 2+length])
								log.Printf("[FW] Версия прошивки: %s\n", firmwareVersion)
							}
						}

					case HID_CMD_REPORT_ID:
						if len(data) > 1 {
							cmd := data[1]
							if cmd == HID_CMD_RST_DFU || cmd == HID_CMD_RST_UAPP || cmd == HID_CMD_RST_STM {
								log.Println("Устройство переходит в режим сброса/DFU. Закрытие устройства.")
								ds.clearDevice(disconnected)

								if !guiMode {
									closeQuit()
									return
								}
								if reconnect() {
									continue
								}
								return
							}
							log.Printf("Получена команда 0x%X с данными: %X\n", cmd, data[2:])
						}

					default:
						log.Printf("Неизвестный report id: %d\n", reportID)
					}

					replyTimeout = missedReadLimit
				} else if replyTimeout > 0 {
					replyTimeout--
				} else {
					log.Println("Устройство не отвечает – превышен таймаут")
					ds.clearDevice(connectionLost)
					if reconnect() {
						continue
					}
					return
				}
			}
		}
	})

	if guiMode {
		ui.Run()
	} else {
		select {
		case <-signals:
		case <-quit:
		}
		// Restore normal handling so another interrupt can force an exit.
		signal.Stop(signals)
	}

	closeQuit()
	waitForWorkers(&wg, cancelUploads)
	ds.clearDevice(disconnected)
	hid.Exit()
	log.Println("Приложение закрыто")
}
