package app

import (
	"context"
	"errors"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"moon/engine"
)

type ScanSummary struct {
	Volume  engine.VolumeInfo  `json:"volume"`
	Metrics engine.ScanMetrics `json:"metrics"`
}

type Application struct {
	ctx      context.Context
	mu       sync.Mutex
	cancel   context.CancelFunc
	scanning bool
	model    *engine.Model
}

func (a *Application) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	a.mu.Unlock()
}

func (a *Application) Shutdown(context.Context) {
	a.CancelScan()
}

func (a *Application) ScanVolume(drive string) (ScanSummary, error) {
	a.mu.Lock()
	if a.scanning {
		a.mu.Unlock()
		return ScanSummary{}, errors.New("a volume scan is already running")
	}
	baseContext := a.ctx
	if baseContext == nil {
		baseContext = context.Background()
	}
	scanContext, cancel := context.WithCancel(baseContext)
	a.cancel = cancel
	a.scanning = true
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.cancel = nil
		a.scanning = false
		a.mu.Unlock()
	}()

	volume, err := engine.OpenVolume(drive)
	if err != nil {
		return ScanSummary{}, err
	}
	defer volume.Close()

	progress := make(chan engine.ScanProgress, 1)
	progressDone := make(chan struct{})
	go func() {
		defer close(progressDone)
		for value := range progress {
			runtime.EventsEmit(baseContext, "scan-progress", value)
		}
	}()
	model, metrics, scanErr := volume.ParseMFT(scanContext, progress)
	close(progress)
	<-progressDone
	if scanErr != nil {
		return ScanSummary{}, scanErr
	}
	a.mu.Lock()
	a.model = model
	a.mu.Unlock()
	return ScanSummary{Volume: volume.Info(), Metrics: metrics}, nil
}

func (a *Application) CancelScan() {
	a.mu.Lock()
	cancel := a.cancel
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}
