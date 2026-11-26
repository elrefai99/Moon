package engine

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
	"www.velocidex.com/golang/go-ntfs/parser"
)

type Extent struct {
	FileOffset int64 `json:"fileOffset"`
	DiskOffset int64 `json:"diskOffset"`
	Length     int64 `json:"length"`
}

type VolumeInfo struct {
	Drive       string   `json:"drive"`
	Serial      string   `json:"serial"`
	SectorSize  uint16   `json:"sectorSize"`
	ClusterSize int64    `json:"clusterSize"`
	VolumeSize  int64    `json:"volumeSize"`
	RecordSize  int64    `json:"recordSize"`
	MFTSize     int64    `json:"mftSize"`
	RecordCount int64    `json:"recordCount"`
	MFTExtents  []Extent `json:"mftExtents"`
}

type Volume struct {
	file   *os.File
	reader *countingReaderAt
	ntfs   *parser.NTFSContext
	mft    io.ReaderAt
	info   VolumeInfo
	close  sync.Once
}

type countingReaderAt struct {
	reader io.ReaderAt
	bytes  atomic.Int64
	time   atomic.Int64
}

func (r *countingReaderAt) ReadAt(buffer []byte, offset int64) (int, error) {
	started := time.Now()
	n, err := r.reader.ReadAt(buffer, offset)
	r.bytes.Add(int64(n))
	r.time.Add(time.Since(started).Nanoseconds())
	return n, err
}

func OpenVolume(input string) (*Volume, error) {
	drive, err := normalizeDrive(input)
	if err != nil {
		return nil, err
	}
	rootPath, err := windows.UTF16PtrFromString(drive + `\`)
	if err != nil {
		return nil, err
	}
	var fileSystem [32]uint16
	if err := windows.GetVolumeInformation(rootPath, nil, 0, nil, nil, nil, &fileSystem[0], uint32(len(fileSystem))); err != nil {
		return nil, fmt.Errorf("cannot inspect volume %s: %w", drive, err)
	}
	if windows.UTF16ToString(fileSystem[:]) != "NTFS" {
		return nil, fmt.Errorf("volume %s uses %s; Moon requires NTFS", drive, windows.UTF16ToString(fileSystem[:]))
	}

	token, err := windows.OpenCurrentProcessToken()
	if err != nil {
		return nil, fmt.Errorf("check Windows elevation: %w", err)
	}
	elevated := token.IsElevated()
	token.Close()
	if !elevated {
		return nil, errors.New("Moon needs elevation. Close it and choose Run as administrator.")
	}

	path, err := windows.UTF16PtrFromString(`\\.\` + drive)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("cannot open raw volume %s; run Moon as administrator and verify the volume: %w", drive, err)
	}
	file := os.NewFile(uintptr(handle), drive)
	reader := &countingReaderAt{reader: file}
	profile := parser.NewNTFSProfile()
	boot := profile.NTFS_BOOT_SECTOR(reader, 0)
	if err := boot.IsValid(); err != nil {
		file.Close()
		return nil, fmt.Errorf("Windows reports %s as NTFS, but its boot sector is invalid: %w", drive, err)
	}

	ntfs, err := parser.GetNTFSContext(reader, 0)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("read NTFS metadata on %s: %w", drive, err)
	}
	mft, err := parser.BootstrapMFT(ntfs)
	if err != nil {
		ntfs.Close()
		file.Close()
		return nil, fmt.Errorf("read MFT map on %s: %w", drive, err)
	}

	clusterSize := ntfs.Boot.ClusterSize()
	recordSize := ntfs.Boot.RecordSize()
	sectorSize := ntfs.Boot.Sector_size()
	volumeSectors := ntfs.Boot.VolumeSize()
	if clusterSize <= 0 || recordSize <= 0 || sectorSize == 0 || volumeSectors <= 0 || volumeSectors > math.MaxInt64/int64(sectorSize) {
		ntfs.Close()
		file.Close()
		return nil, errors.New("NTFS boot sector has invalid size fields")
	}
	volumeSize := volumeSectors * int64(sectorSize)

	root, err := ntfs.GetMFT(0)
	if err != nil {
		ntfs.Close()
		file.Close()
		return nil, fmt.Errorf("read MFT record 0 on %s: %w", drive, err)
	}
	extents := make([]Extent, 0, 4)
	dataAttrs := make([]*parser.NTFS_ATTRIBUTE, 0, 2)
	var mftSize int64
	for _, attr := range root.EnumerateAttributes(ntfs) {
		if attr.Type().Value != 0x80 || attr.Name() != "" {
			continue
		}
		if attr.IsResident() {
			ntfs.Close()
			file.Close()
			return nil, errors.New("MFT $DATA attribute is resident")
		}
		if size := attr.Actual_size(); size > uint64(mftSize) && size <= math.MaxInt64 {
			mftSize = int64(size)
		}
		dataAttrs = append(dataAttrs, attr)
	}
	sort.Slice(dataAttrs, func(i, j int) bool {
		return dataAttrs[i].Runlist_vcn_start() < dataAttrs[j].Runlist_vcn_start()
	})
	var endVCN uint64
	for _, attr := range dataAttrs {
		vcn := attr.Runlist_vcn_start()
		if vcn != endVCN {
			ntfs.Close()
			file.Close()
			return nil, fmt.Errorf("MFT run map has a gap at VCN %d", endVCN)
		}
		for _, run := range attr.RunList() {
			if run.Length <= 0 || run.Offset < 0 || run.RelativeUrnOffset == 0 {
				ntfs.Close()
				file.Close()
				return nil, errors.New("MFT run map contains an invalid or sparse extent")
			}
			if vcn > math.MaxInt64/uint64(clusterSize) || uint64(run.Length) > math.MaxInt64/uint64(clusterSize) || uint64(run.Offset) > math.MaxInt64/uint64(clusterSize) {
				ntfs.Close()
				file.Close()
				return nil, errors.New("MFT run map exceeds supported volume offsets")
			}
			fileOffset := int64(vcn * uint64(clusterSize))
			diskOffset := run.Offset * clusterSize
			length := run.Length * clusterSize
			if fileOffset < mftSize {
				if length > mftSize-fileOffset {
					length = mftSize - fileOffset
				}
				extents = append(extents, Extent{FileOffset: fileOffset, DiskOffset: diskOffset, Length: length})
			}
			vcn += uint64(run.Length)
		}
		endVCN = vcn
	}
	sort.Slice(extents, func(i, j int) bool { return extents[i].FileOffset < extents[j].FileOffset })
	if mftSize <= 0 || mftSize%recordSize != 0 {
		ntfs.Close()
		file.Close()
		return nil, fmt.Errorf("MFT size %d is not a positive multiple of record size %d", mftSize, recordSize)
	}
	if len(extents) == 0 || endVCN > math.MaxInt64/uint64(clusterSize) || endVCN*uint64(clusterSize) < uint64(mftSize) {
		ntfs.Close()
		file.Close()
		return nil, errors.New("MFT run map does not cover the MFT data")
	}
	for i, extent := range extents {
		if extent.Length <= 0 || extent.DiskOffset < 0 || extent.DiskOffset > volumeSize-extent.Length {
			ntfs.Close()
			file.Close()
			return nil, fmt.Errorf("MFT extent %d exceeds volume bounds", i)
		}
	}

	return &Volume{
		file:   file,
		reader: reader,
		ntfs:   ntfs,
		mft:    mft,
		info: VolumeInfo{
			Drive:       drive,
			Serial:      ntfs.Boot.Serial(),
			SectorSize:  sectorSize,
			ClusterSize: clusterSize,
			VolumeSize:  volumeSize,
			RecordSize:  recordSize,
			MFTSize:     mftSize,
			RecordCount: mftSize / recordSize,
			MFTExtents:  extents,
		},
	}, nil
}

func (v *Volume) Info() VolumeInfo {
	info := v.info
	info.MFTExtents = append([]Extent(nil), v.info.MFTExtents...)
	return info
}

func (v *Volume) Close() error {
	var err error
	v.close.Do(func() {
		v.ntfs.Close()
		err = v.file.Close()
	})
	return err
}

func ScanVolume(input string) (VolumeInfo, error) {
	volume, err := OpenVolume(input)
	if err != nil {
		return VolumeInfo{}, err
	}
	defer volume.Close()
	return volume.Info(), nil
}

func normalizeDrive(input string) (string, error) {
	drive := strings.TrimSpace(input)
	drive = strings.TrimSuffix(drive, `\`)
	if len(drive) == 2 && drive[1] == ':' && ((drive[0] >= 'A' && drive[0] <= 'Z') || (drive[0] >= 'a' && drive[0] <= 'z')) {
		return strings.ToUpper(drive), nil
	}
	return "", errors.New("choose a drive letter such as C:")
}
