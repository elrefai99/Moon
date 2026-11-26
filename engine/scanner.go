package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const mftChunkSize = 4 << 20

type scanChunk struct {
	start int64
	data  []byte
}

type chunkMetadata struct {
	nameOffset uint32
	nameLength uint32
	reference  uint64
	parentRef  uint64
	allocated  uint64
	logical    uint64
	entryFlags uint16
	dataFlags  uint16
	state      uint8
}

type parsedChunk struct {
	start       int64
	records     []chunkMetadata
	names       []byte
	read        int64
	parsed      int64
	inUse       int64
	parseErrors int64
	parserTime  time.Duration
}

func (v *Volume) ParseMFT(ctx context.Context, progress chan<- ScanProgress) (*Model, ScanMetrics, error) {
	started := time.Now()
	bytesBefore := v.reader.bytes.Load()
	readerTimeBefore := v.reader.time.Load()
	var memoryBefore runtime.MemStats
	runtime.ReadMemStats(&memoryBefore)

	recordCount := v.info.RecordCount
	if recordCount <= 0 || uint64(recordCount) > uint64(int(^uint(0)>>1)) {
		return nil, ScanMetrics{}, errors.New("MFT record count exceeds process limits")
	}
	model := newModel(int(recordCount))
	workers := runtime.GOMAXPROCS(0)
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	recordsPerChunk := int64(mftChunkSize) / v.info.RecordSize
	if recordsPerChunk < 1 {
		recordsPerChunk = 1
	}
	chunkBytes64 := recordsPerChunk * v.info.RecordSize
	if chunkBytes64 > int64(^uint(0)>>1) {
		return nil, ScanMetrics{}, errors.New("MFT record size exceeds process limits")
	}
	chunkBytes := int(chunkBytes64)
	chunks := make(chan scanChunk, workers*2)
	results := make(chan parsedChunk, workers*2)
	readErrors := make(chan error, 1)
	var pool sync.Pool
	pool.New = func() any { return make([]byte, chunkBytes) }
	var parserTime atomic.Int64
	var workerGroup sync.WaitGroup
	scanContext, cancel := context.WithCancel(ctx)
	defer cancel()
	stopRSS := startPeakWorkingSet()
	defer stopRSS()

	go func() {
		defer close(chunks)
		var readErr error
		for offset, record := int64(0), int64(0); offset < v.info.MFTSize; {
			if err := scanContext.Err(); err != nil {
				readErr = err
				break
			}
			size := chunkBytes
			if remaining := v.info.MFTSize - offset; int64(size) > remaining {
				size = int(remaining)
			}
			buffer := pool.Get().([]byte)[:size]
			n, err := v.mft.ReadAt(buffer, offset)
			if n != size {
				pool.Put(buffer[:cap(buffer)])
				if err == nil {
					err = errors.New("unexpected end of MFT data")
				}
				readErr = fmt.Errorf("read MFT at offset %d: got %d of %d bytes: %w", offset, n, size, err)
				break
			}
			chunk := scanChunk{start: record, data: buffer}
			select {
			case chunks <- chunk:
				offset += int64(size)
				record += int64(size) / v.info.RecordSize
			case <-scanContext.Done():
				pool.Put(buffer[:cap(buffer)])
				readErr = scanContext.Err()
			}
			if readErr != nil {
				break
			}
		}
		readErrors <- readErr
	}()

	for worker := 0; worker < workers; worker++ {
		workerGroup.Add(1)
		go func() {
			defer workerGroup.Done()
			parser := newLibraryRecordParser(v.ntfs)
			for chunk := range chunks {
				batch := parseChunk(parser, chunk, v.info.RecordSize)
				pool.Put(chunk.data[:cap(chunk.data)])
				parserTime.Add(int64(batch.parserTime))
				select {
				case results <- batch:
				case <-scanContext.Done():
					return
				}
			}
		}()
	}
	go func() {
		workerGroup.Wait()
		close(results)
	}()

	var recordsRead, recordsParsed, recordsInUse, parseErrors int64
	var collectErr error
	for batch := range results {
		recordsRead += batch.read
		recordsParsed += batch.parsed
		recordsInUse += batch.inUse
		parseErrors += batch.parseErrors
		if collectErr == nil {
			collectErr = model.addChunk(batch)
			if collectErr != nil {
				cancel()
			}
		}
		publishProgress(progress, ScanProgress{
			RecordsRead:   recordsRead,
			RecordsParsed: recordsParsed,
			RecordsInUse:  recordsInUse,
			ParseErrors:   parseErrors,
			TotalRecords:  recordCount,
			BytesRead:     v.reader.bytes.Load() - bytesBefore,
		})
	}
	readErr := <-readErrors
	if collectErr != nil {
		return nil, ScanMetrics{}, collectErr
	}
	if ctx.Err() != nil {
		return nil, ScanMetrics{}, ctx.Err()
	}
	if readErr != nil {
		return nil, ScanMetrics{}, readErr
	}
	if recordsRead != recordCount {
		return nil, ScanMetrics{}, fmt.Errorf("read %d MFT records; expected %d", recordsRead, recordCount)
	}

	ended := time.Now()
	var memoryAfter runtime.MemStats
	runtime.ReadMemStats(&memoryAfter)
	elapsed := ended.Sub(started)
	metrics := ScanMetrics{
		RecordsRead:   recordsRead,
		RecordsParsed: recordsParsed,
		RecordsInUse:  recordsInUse,
		ParseErrors:   parseErrors,
		BytesRead:     v.reader.bytes.Load() - bytesBefore,
		Duration:      elapsed,
		ParserTime:    time.Duration(parserTime.Load()),
		ReaderTime:    time.Duration(v.reader.time.Load() - readerTimeBefore),
		PeakRSSBytes:  stopRSS(),
	}
	if elapsed > 0 {
		seconds := elapsed.Seconds()
		metrics.RecordsPerSecond = float64(recordsRead) / seconds
		metrics.ReadMBPerSecond = float64(metrics.BytesRead) / seconds / (1 << 20)
	}
	if recordsRead > 0 {
		metrics.AllocationsPerRecord = float64(memoryAfter.Mallocs-memoryBefore.Mallocs) / float64(recordsRead)
	}
	publishProgress(progress, ScanProgress{
		RecordsRead:   recordsRead,
		RecordsParsed: recordsParsed,
		RecordsInUse:  recordsInUse,
		ParseErrors:   parseErrors,
		TotalRecords:  recordCount,
		BytesRead:     metrics.BytesRead,
	})
	return model, metrics, nil
}

func newModel(records int) *Model {
	nameCapacity := 0
	if records <= int(^uint(0)>>1)/16 {
		nameCapacity = records * 16
	}
	return &Model{
		references:     make([]uint64, records),
		parentRefs:     make([]uint64, records),
		nameOffsets:    make([]uint64, records),
		nameLengths:    make([]uint32, records),
		allocatedSizes: make([]uint64, records),
		logicalSizes:   make([]uint64, records),
		entryFlags:     make([]uint16, records),
		dataFlags:      make([]uint16, records),
		states:         make([]uint8, records),
		names:          make([]byte, 0, nameCapacity),
	}
}

func parseChunk(parser recordParser, chunk scanChunk, recordSize int64) parsedChunk {
	records := len(chunk.data) / int(recordSize)
	batch := parsedChunk{
		start:   chunk.start,
		records: make([]chunkMetadata, records),
	}
	started := time.Now()
	for i := 0; i < records; i++ {
		start := i * int(recordSize)
		meta, err := parser.Parse(chunk.data[start:start+int(recordSize)], chunk.start+int64(i))
		batch.read++
		if err != nil {
			batch.parseErrors++
			batch.records[i].state = StateRead | StateParseError
			continue
		}
		batch.parsed++
		if meta.state&StateInUse != 0 {
			batch.inUse++
		}
		item := chunkMetadata{
			reference:  meta.reference,
			parentRef:  meta.parentRef,
			allocated:  meta.allocatedSize,
			logical:    meta.logicalSize,
			entryFlags: meta.entryFlags,
			dataFlags:  meta.dataFlags,
			state:      meta.state,
		}
		if meta.name != "" {
			if len(batch.names) > math.MaxUint32 || len(meta.name) > math.MaxUint32-len(batch.names) {
				batch.parseErrors++
				batch.records[i].state = StateRead | StateParseError
				continue
			}
			item.nameOffset = uint32(len(batch.names))
			item.nameLength = uint32(len(meta.name))
			batch.names = append(batch.names, meta.name...)
		}
		batch.records[i] = item
	}
	batch.parserTime = time.Since(started)
	return batch
}

func (m *Model) addChunk(batch parsedChunk) error {
	if batch.start < 0 || batch.start+int64(len(batch.records)) > int64(len(m.references)) {
		return errors.New("parser returned MFT records outside the MFT range")
	}
	for i, item := range batch.records {
		index := int(batch.start) + i
		m.states[index] = item.state
		if item.state&StateInUse != 0 {
			m.references[index] = item.reference
			m.parentRefs[index] = item.parentRef
			m.allocatedSizes[index] = item.allocated
			m.logicalSizes[index] = item.logical
			m.entryFlags[index] = item.entryFlags
			m.dataFlags[index] = item.dataFlags
		}
		if item.nameLength == 0 {
			continue
		}
		start := uint64(item.nameOffset)
		end := start + uint64(item.nameLength)
		if end > uint64(len(batch.names)) {
			return errors.New("parser returned an invalid name range")
		}
		m.nameOffsets[index] = uint64(len(m.names))
		m.nameLengths[index] = item.nameLength
		m.names = append(m.names, batch.names[start:end]...)
	}
	return nil
}

func publishProgress(progress chan<- ScanProgress, value ScanProgress) {
	if progress == nil {
		return
	}
	select {
	case progress <- value:
	default:
	}
}

type processMemoryCounters struct {
	Size                  uint32
	PageFaultCount        uint32
	PeakWorkingSetSize    uintptr
	WorkingSetSize        uintptr
	PeakPagedPoolUsage    uintptr
	PagedPoolUsage        uintptr
	PeakNonPagedPoolUsage uintptr
	NonPagedPoolUsage     uintptr
	PagefileUsage         uintptr
	PeakPagefileUsage     uintptr
	PrivateUsage          uintptr
}

func startPeakWorkingSet() func() uint64 {
	var peak atomic.Uint64
	if value, err := currentWorkingSet(); err == nil {
		peak.Store(value)
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	var result uint64
	var stopOnce sync.Once
	ticker := time.NewTicker(50 * time.Millisecond)
	go func() {
		defer ticker.Stop()
		defer close(done)
		for {
			select {
			case <-stop:
				result = peak.Load()
				return
			case <-ticker.C:
				if value, err := currentWorkingSet(); err == nil {
					for current := peak.Load(); value > current && !peak.CompareAndSwap(current, value); current = peak.Load() {
					}
				}
			}
		}
	}()
	return func() uint64 {
		stopOnce.Do(func() { close(stop) })
		<-done
		return result
	}
}

func currentWorkingSet() (uint64, error) {
	dll := windows.NewLazySystemDLL("psapi.dll")
	proc := dll.NewProc("GetProcessMemoryInfo")
	if err := dll.Load(); err != nil {
		return 0, err
	}
	if err := proc.Find(); err != nil {
		return 0, err
	}
	process, err := windows.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	var counters processMemoryCounters
	counters.Size = uint32(unsafe.Sizeof(counters))
	result, _, callErr := proc.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
	if result == 0 {
		if callErr != syscall.Errno(0) {
			return 0, callErr
		}
		return 0, errors.New("GetProcessMemoryInfo failed")
	}
	return uint64(counters.WorkingSetSize), nil
}
