package engine

import (
	"errors"
	"testing"
)

type testRecordParser struct{}

func (testRecordParser) Parse(raw []byte, recordNumber int64) (recordMetadata, error) {
	switch raw[0] {
	case 1:
		return recordMetadata{
			reference:     uint64(recordNumber) | 0x0007000000000000,
			parentRef:     9,
			name:          "alpha.txt",
			allocatedSize: 4096,
			logicalSize:   12,
			entryFlags:    1,
			state:         StateRead | StateInUse | StateNamed,
		}, nil
	case 2:
		return recordMetadata{state: StateRead}, nil
	default:
		return recordMetadata{}, errors.New("invalid record")
	}
}

func TestParseChunkAndModel(t *testing.T) {
	chunk := scanChunk{start: 1, data: []byte{1, 0, 2, 0}}
	batch := parseChunk(testRecordParser{}, chunk, 2)
	if batch.read != 2 || batch.parsed != 2 || batch.inUse != 1 || batch.parseErrors != 0 {
		t.Fatalf("unexpected parse counts: %+v", batch)
	}
	model := newModel(3)
	if err := model.addChunk(batch); err != nil {
		t.Fatal(err)
	}
	record, ok := model.Record(1)
	if !ok {
		t.Fatal("active record missing")
	}
	if record.Name != "alpha.txt" || record.ParentRef != 9 || record.AllocatedSize != 4096 || record.LogicalSize != 12 {
		t.Fatalf("unexpected record: %+v", record)
	}
	if record.Reference != 0x0007000000000001 || record.State&StateNamed == 0 {
		t.Fatalf("unexpected record identity or state: %+v", record)
	}
	unused, ok := model.Record(2)
	if !ok || unused.State&StateInUse != 0 || unused.Name != "" {
		t.Fatalf("unexpected unused record: %+v, %t", unused, ok)
	}
	if _, ok := model.Record(0); ok {
		t.Fatal("unread record returned")
	}
}

func TestAddChunkRejectsOutOfRangeRecords(t *testing.T) {
	model := newModel(1)
	err := model.addChunk(parsedChunk{start: 1, records: []chunkMetadata{{state: StateRead}}})
	if err == nil {
		t.Fatal("out-of-range chunk succeeded")
	}
}

func TestFileNameRank(t *testing.T) {
	if fileNameRank(1) <= fileNameRank(2) || fileNameRank(3) <= fileNameRank(2) {
		t.Fatal("Win32 names must rank above DOS names")
	}
}
