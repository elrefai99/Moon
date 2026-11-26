package engine

import "time"

const (
	StateRead uint8 = 1 << iota
	StateInUse
	StateDirectory
	StateNamed
	StateParseError
)

const (
	DataCompressed uint16 = 1 << iota
	DataEncrypted
	DataSparse uint16 = 1 << 15
)

type Record struct {
	Reference     uint64 `json:"reference"`
	ParentRef     uint64 `json:"parentRef"`
	Name          string `json:"name"`
	AllocatedSize uint64 `json:"allocatedSize"`
	LogicalSize   uint64 `json:"logicalSize"`
	EntryFlags    uint16 `json:"entryFlags"`
	DataFlags     uint16 `json:"dataFlags"`
	State         uint8  `json:"state"`
}

type Model struct {
	references     []uint64
	parentRefs     []uint64
	nameOffsets    []uint64
	nameLengths    []uint32
	allocatedSizes []uint64
	logicalSizes   []uint64
	entryFlags     []uint16
	dataFlags      []uint16
	states         []uint8
	names          []byte
}

type ScanProgress struct {
	RecordsRead   int64 `json:"recordsRead"`
	RecordsParsed int64 `json:"recordsParsed"`
	RecordsInUse  int64 `json:"recordsInUse"`
	ParseErrors   int64 `json:"parseErrors"`
	TotalRecords  int64 `json:"totalRecords"`
	BytesRead     int64 `json:"bytesRead"`
}

type ScanMetrics struct {
	RecordsRead          int64         `json:"recordsRead"`
	RecordsParsed        int64         `json:"recordsParsed"`
	RecordsInUse         int64         `json:"recordsInUse"`
	ParseErrors          int64         `json:"parseErrors"`
	BytesRead            int64         `json:"bytesRead"`
	Duration             time.Duration `json:"duration"`
	RecordsPerSecond     float64       `json:"recordsPerSecond"`
	ReadMBPerSecond      float64       `json:"readMBPerSecond"`
	PeakRSSBytes         uint64        `json:"peakRssBytes"`
	AllocationsPerRecord float64       `json:"allocationsPerRecord"`
	ReaderTime           time.Duration `json:"readerTime"`
	ParserTime           time.Duration `json:"parserTime"`
}

func (m *Model) RecordCount() int64 {
	return int64(len(m.references))
}

func (m *Model) Record(index int64) (Record, bool) {
	if index < 0 || index >= int64(len(m.references)) || m.states[index]&StateRead == 0 {
		return Record{}, false
	}
	nameStart := m.nameOffsets[index]
	nameEnd := nameStart + uint64(m.nameLengths[index])
	return Record{
		Reference:     m.references[index],
		ParentRef:     m.parentRefs[index],
		Name:          string(m.names[nameStart:nameEnd]),
		AllocatedSize: m.allocatedSizes[index],
		LogicalSize:   m.logicalSizes[index],
		EntryFlags:    m.entryFlags[index],
		DataFlags:     m.dataFlags[index],
		State:         m.states[index],
	}, true
}
