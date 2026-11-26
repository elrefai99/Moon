package engine

import (
	"bytes"
	"errors"
	"math"

	"www.velocidex.com/golang/go-ntfs/parser"
)

type recordParser interface {
	Parse([]byte, int64) (recordMetadata, error)
}

type recordMetadata struct {
	reference     uint64
	parentRef     uint64
	name          string
	allocatedSize uint64
	logicalSize   uint64
	entryFlags    uint16
	dataFlags     uint16
	state         uint8
}

type libraryRecordParser struct {
	ntfs    *parser.NTFSContext
	profile *parser.NTFSProfile
}

func newLibraryRecordParser(ntfs *parser.NTFSContext) recordParser {
	return &libraryRecordParser{ntfs: ntfs, profile: parser.NewNTFSProfile()}
}

func (p *libraryRecordParser) Parse(raw []byte, recordNumber int64) (recordMetadata, error) {
	reader := bytes.NewReader(raw)
	entry := p.profile.MFT_ENTRY(reader, 0)
	flags := entry.Flags()
	meta := recordMetadata{state: StateRead}
	if !flags.IsSet("ALLOCATED") {
		return meta, nil
	}
	if !entry.Magic().IsValid() {
		return recordMetadata{}, errors.New("invalid MFT record signature")
	}

	fixed, err := parser.FixUpDiskMFTEntry(entry)
	if err != nil {
		return recordMetadata{}, err
	}
	entry = p.profile.MFT_ENTRY(fixed, 0)
	flags = entry.Flags()
	meta.reference = uint64(entry.Sequence_value())<<48 | (uint64(recordNumber) & 0x0000FFFFFFFFFFFF)
	meta.entryFlags = uint16(flags.Value)
	meta.state |= StateInUse
	if flags.IsSet("DIRECTORY") {
		meta.state |= StateDirectory
	}

	bestNameRank := -1
	for _, attr := range entry.EnumerateAttributes(p.ntfs) {
		switch attr.Type().Value {
		case 0x30:
			fileName := p.profile.FILE_NAME(attr.Data(p.ntfs), 0)
			name := fileName.Name()
			rank := fileNameRank(fileName.NameType().Value)
			if name != "" && (rank > bestNameRank || rank == bestNameRank && (meta.name == "" || name < meta.name || name == meta.name && fileName.MftReference() < meta.parentRef)) {
				meta.name = name
				meta.parentRef = fileName.MftReference()
				bestNameRank = rank
			}
		case 0x80:
			if !attr.IsResident() && attr.Runlist_vcn_start() != 0 {
				continue
			}
			logicalSize := uint64(attr.DataSize())
			allocatedSize := uint64(0)
			if !attr.IsResident() {
				allocatedSize = attr.Allocated_size()
			}
			if math.MaxUint64-meta.logicalSize < logicalSize || math.MaxUint64-meta.allocatedSize < allocatedSize {
				return recordMetadata{}, errors.New("file stream size overflow")
			}
			meta.logicalSize += logicalSize
			meta.allocatedSize += allocatedSize
			meta.dataFlags |= uint16(*attr.Flags())
		}
	}
	if meta.name != "" {
		meta.state |= StateNamed
	}
	return meta, nil
}

func fileNameRank(nameType uint64) int {
	switch nameType {
	case 1, 3:
		return 3
	case 0:
		return 2
	case 2:
		return 1
	default:
		return 0
	}
}
