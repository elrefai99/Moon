package app

import "moon/engine"

type Application struct{}

func (Application) ScanVolume(drive string) (engine.VolumeInfo, error) {
	return engine.ScanVolume(drive)
}
