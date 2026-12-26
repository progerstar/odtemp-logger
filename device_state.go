package main

import (
	"sync"
	"time"

	"github.com/sstallion/go-hid"
)

type deviceStatus uint8

const (
	searching deviceStatus = iota
	waiting
	measuring
	disconnected
	connectionLost
)

type deviceView struct {
	status deviceStatus
	sample SensorSample
}

// Only the HID reader changes the connection. Publish its status and latest
// sample together so the UI never mixes two different connections.
type DeviceState struct {
	mutex      sync.Mutex
	dev        *hid.Device
	generation uint64
	view       deviceView
}

func (ds *DeviceState) setDevice(dev *hid.Device) {
	ds.mutex.Lock()
	defer ds.mutex.Unlock()
	ds.dev = dev
	ds.generation++
	ds.view = deviceView{status: waiting}
}

func (ds *DeviceState) clearDevice(reason deviceStatus) {
	ds.mutex.Lock()
	dev := ds.dev
	ds.dev = nil
	ds.view = deviceView{status: reason}
	ds.mutex.Unlock()
	if dev != nil {
		dev.Close()
	}
}

func (ds *DeviceState) getDevice() *hid.Device {
	ds.mutex.Lock()
	defer ds.mutex.Unlock()
	return ds.dev
}

func (ds *DeviceState) isCurrent(gen uint64) bool {
	ds.mutex.Lock()
	defer ds.mutex.Unlock()
	return ds.generation == gen && (ds.view.status == waiting || ds.view.status == measuring)
}

func (ds *DeviceState) addSample(at time.Time, temp, humidity float64, hasHumidity bool) SensorSample {
	ds.mutex.Lock()
	defer ds.mutex.Unlock()
	sample := SensorSample{
		Temperature: temp,
		Humidity:    humidity,
		HasHumidity: hasHumidity,
		At:          at,
		Gen:         ds.generation,
	}
	ds.view = deviceView{status: measuring, sample: sample}
	return sample
}

func (ds *DeviceState) snapshot() deviceView {
	ds.mutex.Lock()
	defer ds.mutex.Unlock()
	return ds.view
}
