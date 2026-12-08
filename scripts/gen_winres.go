//go:build ignore

// gen_winres generates a deterministic Windows COFF (.syso) resource object
// embedding an .ico file (RT_ICON + RT_GROUP_ICON) using only the Go standard
// library — no external windres or rsrc binary required.
//
// Usage:
//
//	go run ./scripts/gen_winres.go -ico assets/icons/si-voice.ico -out cmd/siyin-app/rsrc_windows_amd64.syso
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const (
	rtIcon      = 3
	rtGroupIcon = 14
	langEnUS    = 0x0409

	imageFileMachineAMD64 = 0x8664
	imageFileMachineI386  = 0x014c
	imageFileMachineARM64 = 0xaa64

	imageRelAMD64Addr32NB = 0x0003
	imageRelI386Dir32NB   = 0x0007
	imageRelARM64Addr32NB = 0x0002

	// IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_ALIGN_4BYTES | IMAGE_SCN_MEM_READ
	rsrcSectionCharacteristics = 0x40300040
	imageSymClassStatic        = 3
)

type icoEntry struct {
	width      uint8
	height     uint8
	colorCount uint8
	reserved   uint8
	planes     uint16
	bitCount   uint16
	bytesInRes uint32
	data       []byte
}

type rsrcItem struct {
	id   uint32
	data []byte
}

type rsrcType struct {
	id    uint32
	items []rsrcItem
}

func main() {
	icoPath := flag.String("ico", "assets/icons/si-voice.ico", "path to input .ico file")
	outPath := flag.String("out", "cmd/siyin-app/rsrc_windows_amd64.syso", "path to output .syso COFF resource file")
	arch := flag.String("arch", "amd64", "target Windows architecture (amd64, 386, arm64)")
	flag.Parse()

	if err := generate(*icoPath, *outPath, *arch); err != nil {
		fmt.Fprintf(os.Stderr, "gen_winres: %v\n", err)
		os.Exit(1)
	}
}

func generate(icoPath, outPath, arch string) error {
	var machine uint16
	var relocType uint16
	var characteristics uint16
	switch arch {
	case "amd64":
		machine = imageFileMachineAMD64
		relocType = imageRelAMD64Addr32NB
		characteristics = 0x0000
	case "386":
		machine = imageFileMachineI386
		relocType = imageRelI386Dir32NB
		characteristics = 0x0104
	case "arm64":
		machine = imageFileMachineARM64
		relocType = imageRelARM64Addr32NB
		characteristics = 0x0000
	default:
		return fmt.Errorf("unsupported arch %q (expected amd64, 386, or arm64)", arch)
	}

	rawICO, err := os.ReadFile(icoPath)
	if err != nil {
		return fmt.Errorf("read ico %s: %w", icoPath, err)
	}
	entries, err := parseICO(rawICO)
	if err != nil {
		return fmt.Errorf("parse ico %s: %w", icoPath, err)
	}

	iconItems := make([]rsrcItem, 0, len(entries))
	for i, e := range entries {
		iconItems = append(iconItems, rsrcItem{
			id:   uint32(i + 1),
			data: e.data,
		})
	}
	groupData := buildGroupIcon(entries)

	types := []rsrcType{
		{id: rtIcon, items: iconItems},
		{id: rtGroupIcon, items: []rsrcItem{{id: 1, data: groupData}}},
	}

	rsrcBytes, relocOffsets := buildRsrcSection(types)
	coff := buildCOFF(machine, characteristics, relocType, rsrcBytes, relocOffsets)

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", filepath.Dir(outPath), err)
	}
	tmp := outPath + ".tmp"
	if err := os.WriteFile(tmp, coff, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename %s -> %s: %w", tmp, outPath, err)
	}
	fmt.Printf("gen_winres: wrote %s (%d bytes, %d icon images, arch=%s)\n", outPath, len(coff), len(entries), arch)
	return nil
}

func parseICO(raw []byte) ([]icoEntry, error) {
	if len(raw) < 6 {
		return nil, fmt.Errorf("file too short (%d bytes)", len(raw))
	}
	reserved := binary.LittleEndian.Uint16(raw[0:2])
	typ := binary.LittleEndian.Uint16(raw[2:4])
	count := int(binary.LittleEndian.Uint16(raw[4:6]))
	if reserved != 0 || typ != 1 {
		return nil, fmt.Errorf("invalid ICO header (reserved=%d, type=%d)", reserved, typ)
	}
	if count <= 0 {
		return nil, fmt.Errorf("ICO contains no images")
	}
	if len(raw) < 6+count*16 {
		return nil, fmt.Errorf("truncated ICO directory")
	}
	entries := make([]icoEntry, 0, count)
	for i := 0; i < count; i++ {
		off := 6 + i*16
		e := icoEntry{
			width:      raw[off+0],
			height:     raw[off+1],
			colorCount: raw[off+2],
			reserved:   raw[off+3],
			planes:     binary.LittleEndian.Uint16(raw[off+4 : off+6]),
			bitCount:   binary.LittleEndian.Uint16(raw[off+6 : off+8]),
			bytesInRes: binary.LittleEndian.Uint32(raw[off+8 : off+12]),
		}
		imgOff := binary.LittleEndian.Uint32(raw[off+12 : off+16])
		end := uint64(imgOff) + uint64(e.bytesInRes)
		if e.bytesInRes == 0 || end > uint64(len(raw)) {
			return nil, fmt.Errorf("invalid image bounds for entry %d (offset=%d size=%d)", i, imgOff, e.bytesInRes)
		}
		if e.planes == 0 {
			e.planes = 1
		}
		e.data = raw[imgOff:end]
		entries = append(entries, e)
	}
	return entries, nil
}

func buildGroupIcon(entries []icoEntry) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))            // idReserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))            // idType (RT_ICON)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(entries))) // idCount
	for i, e := range entries {
		buf.WriteByte(e.width)
		buf.WriteByte(e.height)
		buf.WriteByte(e.colorCount)
		buf.WriteByte(e.reserved)
		_ = binary.Write(&buf, binary.LittleEndian, e.planes)
		_ = binary.Write(&buf, binary.LittleEndian, e.bitCount)
		_ = binary.Write(&buf, binary.LittleEndian, e.bytesInRes)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(i+1)) // nID (1-based RT_ICON ID)
	}
	return buf.Bytes()
}

func align4(n uint32) uint32 {
	return (n + 3) &^ 3
}

func writeResDir(buf *bytes.Buffer, idEntries uint16) {
	_ = binary.Write(buf, binary.LittleEndian, uint32(0)) // Characteristics
	_ = binary.Write(buf, binary.LittleEndian, uint32(0)) // TimeDateStamp
	_ = binary.Write(buf, binary.LittleEndian, uint16(0)) // MajorVersion
	_ = binary.Write(buf, binary.LittleEndian, uint16(0)) // MinorVersion
	_ = binary.Write(buf, binary.LittleEndian, uint16(0)) // NumberOfNamedEntries
	_ = binary.Write(buf, binary.LittleEndian, idEntries) // NumberOfIdEntries
}

func writeResDirEntry(buf *bytes.Buffer, id, offset uint32) {
	_ = binary.Write(buf, binary.LittleEndian, id)
	_ = binary.Write(buf, binary.LittleEndian, offset)
}

func buildRsrcSection(types []rsrcType) ([]byte, []uint32) {
	sort.Slice(types, func(i, j int) bool { return types[i].id < types[j].id })
	totalItems := 0
	for i := range types {
		sort.Slice(types[i].items, func(a, b int) bool { return types[i].items[a].id < types[i].items[b].id })
		totalItems += len(types[i].items)
	}

	// Calculate offsets across the 5 regions of .rsrc:
	// 1. Level-1 root directory
	off := uint32(16 + 8*len(types))

	// 2. Level-2 type directories
	typeDirOff := make([]uint32, len(types))
	for i, t := range types {
		typeDirOff[i] = off
		off += uint32(16 + 8*len(t.items))
	}

	// 3. Level-3 language directories (one per item)
	langDirOff := make([][]uint32, len(types))
	for i, t := range types {
		langDirOff[i] = make([]uint32, len(t.items))
		for j := range t.items {
			langDirOff[i][j] = off
			off += 24 // 16-byte dir header + 1 x 8-byte entry
		}
	}

	// 4. IMAGE_RESOURCE_DATA_ENTRY records (one per item)
	dataEntryOff := make([][]uint32, len(types))
	relocOffsets := make([]uint32, 0, totalItems)
	for i, t := range types {
		dataEntryOff[i] = make([]uint32, len(t.items))
		for j := range t.items {
			dataEntryOff[i][j] = off
			relocOffsets = append(relocOffsets, off)
			off += 16
		}
	}

	// 5. Payload blobs (4-byte aligned)
	blobOff := make([][]uint32, len(types))
	for i, t := range types {
		blobOff[i] = make([]uint32, len(t.items))
		for j, it := range t.items {
			off = align4(off)
			blobOff[i][j] = off
			off += uint32(len(it.data))
		}
	}
	totalSize := align4(off)

	var buf bytes.Buffer
	buf.Grow(int(totalSize))

	// Emit Level-1 root directory
	writeResDir(&buf, uint16(len(types)))
	for i, t := range types {
		writeResDirEntry(&buf, t.id, 0x80000000|typeDirOff[i])
	}

	// Emit Level-2 type directories
	for i, t := range types {
		writeResDir(&buf, uint16(len(t.items)))
		for j, it := range t.items {
			writeResDirEntry(&buf, it.id, 0x80000000|langDirOff[i][j])
		}
	}

	// Emit Level-3 language directories
	for i, t := range types {
		for j := range t.items {
			writeResDir(&buf, 1)
			writeResDirEntry(&buf, langEnUS, dataEntryOff[i][j])
		}
	}

	// Emit IMAGE_RESOURCE_DATA_ENTRY table
	for i, t := range types {
		for j, it := range t.items {
			_ = binary.Write(&buf, binary.LittleEndian, blobOff[i][j])     // OffsetToData (relocated)
			_ = binary.Write(&buf, binary.LittleEndian, uint32(len(it.data))) // Size
			_ = binary.Write(&buf, binary.LittleEndian, uint32(0))         // CodePage
			_ = binary.Write(&buf, binary.LittleEndian, uint32(0))         // Reserved
		}
	}

	// Emit aligned payload blobs
	for i, t := range types {
		for j, it := range t.items {
			for uint32(buf.Len()) < blobOff[i][j] {
				buf.WriteByte(0)
			}
			buf.Write(it.data)
		}
	}
	for uint32(buf.Len()) < totalSize {
		buf.WriteByte(0)
	}
	return buf.Bytes(), relocOffsets
}

func buildCOFF(machine, characteristics, relocType uint16, rsrcBytes []byte, relocOffsets []uint32) []byte {
	const (
		coffHeaderSize    = 20
		sectionHeaderSize = 40
		relocSize         = 10
	)
	rawDataOff := uint32(coffHeaderSize + sectionHeaderSize)
	relocOff := rawDataOff + uint32(len(rsrcBytes))
	symTableOff := relocOff + uint32(len(relocOffsets)*relocSize)

	var buf bytes.Buffer

	// IMAGE_FILE_HEADER (20 bytes)
	_ = binary.Write(&buf, binary.LittleEndian, machine)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))       // NumberOfSections
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))       // TimeDateStamp
	_ = binary.Write(&buf, binary.LittleEndian, symTableOff)     // PointerToSymbolTable
	_ = binary.Write(&buf, binary.LittleEndian, uint32(1))       // NumberOfSymbols
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))       // SizeOfOptionalHeader
	_ = binary.Write(&buf, binary.LittleEndian, characteristics) // Characteristics

	// IMAGE_SECTION_HEADER (40 bytes)
	var secName [8]byte
	copy(secName[:], ".rsrc")
	buf.Write(secName[:])
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                          // VirtualSize
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                          // VirtualAddress
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(rsrcBytes)))             // SizeOfRawData
	_ = binary.Write(&buf, binary.LittleEndian, rawDataOff)                         // PointerToRawData
	_ = binary.Write(&buf, binary.LittleEndian, relocOff)                           // PointerToRelocations
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                          // PointerToLinenumbers
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(relocOffsets)))          // NumberOfRelocations
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))                          // NumberOfLinenumbers
	_ = binary.Write(&buf, binary.LittleEndian, uint32(rsrcSectionCharacteristics)) // Characteristics

	// Raw .rsrc section data
	buf.Write(rsrcBytes)

	// Relocations (10 bytes each)
	for _, ro := range relocOffsets {
		_ = binary.Write(&buf, binary.LittleEndian, ro)        // VirtualAddress
		_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // SymbolTableIndex (.rsrc)
		_ = binary.Write(&buf, binary.LittleEndian, relocType) // Type
	}

	// Symbol table: single static symbol ".rsrc" (18 bytes)
	buf.Write(secName[:])
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&buf, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0)) // Type
	buf.WriteByte(imageSymClassStatic)                     // StorageClass
	buf.WriteByte(0)                                       // NumberOfAuxSymbols

	// Empty COFF string table (4-byte length = 4)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(4))

	return buf.Bytes()
}
