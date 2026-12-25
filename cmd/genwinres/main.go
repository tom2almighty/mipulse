package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"image/png"
	"os"

	"github.com/egoist/mygo/ui"
	"github.com/tom2almighty/mipulse/assets"
)

func main() {
	svg, err := ui.ParseSVG(assets.LogoSVG)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse logo.svg: %v\n", err)
		os.Exit(1)
	}

	sizes := []int{16, 32, 48, 256}
	icons := make([][]byte, len(sizes))
	for i, sz := range sizes {
		img := svg.Image(sz, sz, color.Black)
		if img == nil {
			fmt.Fprintf(os.Stderr, "rasterize %dx%d failed\n", sz, sz)
			os.Exit(1)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			fmt.Fprintf(os.Stderr, "encode png %dx%d: %v\n", sz, sz, err)
			os.Exit(1)
		}
		icons[i] = buf.Bytes()
	}

	grpData := buildGroupIconDir(sizes, icons)
	syso := buildRsrcCOFF(icons, grpData)

	if err := os.WriteFile("rsrc_windows_amd64.syso", syso, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write rsrc_windows_amd64.syso: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Generated rsrc_windows_amd64.syso (%d bytes)\n", len(syso))
}

func buildGroupIconDir(sizes []int, icons [][]byte) []byte {
	var buf bytes.Buffer
	// GRPICONDIR header: Reserved(0), Type(1 = icon), Count
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(sizes)))

	for i, sz := range sizes {
		dim := uint8(sz)
		if sz >= 256 {
			dim = 0 // 0 represents 256px in ICO/GRPICONDIR
		}
		_ = buf.WriteByte(dim)                                             // bWidth
		_ = buf.WriteByte(dim)                                             // bHeight
		_ = buf.WriteByte(0)                                               // bColorCount
		_ = buf.WriteByte(0)                                               // bReserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))             // wPlanes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))            // wBitCount
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(icons[i]))) // dwBytesInRes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(i+1))           // nID (matches RT_ICON resource ID)
	}
	return buf.Bytes()
}

type resDirHeader struct {
	Characteristics      uint32
	TimeDateStamp        uint32
	MajorVersion         uint16
	MinorVersion         uint16
	NumberOfNamedEntries uint16
	NumberOfIdEntries    uint16
}

type resDirEntry struct {
	NameOrID     uint32
	OffsetToData uint32
}

type resDataEntry struct {
	OffsetToData uint32
	Size         uint32
	CodePage     uint32
	Reserved     uint32
}

func align4(v int) int {
	return (v + 3) &^ 3
}

func buildRsrcCOFF(icons [][]byte, grpData []byte) []byte {
	const (
		rtIcon      = 3
		rtGroupIcon = 14
		langEnUS    = 0x0409

		dirSize   = 16
		entrySize = 8
		dataSize  = 16
	)

	// Layout inside .rsrc:
	// 0: Root dir (2 ID entries: RT_ICON=3, RT_GROUP_ICON=14)
	rootOff := 0
	typeIconOff := rootOff + dirSize + 2*entrySize
	typeGroupOff := typeIconOff + dirSize + len(icons)*entrySize

	// Level 3 language directories (one per leaf: 4 icons + 1 group icon)
	langIconOffs := make([]int, len(icons))
	cur := typeGroupOff + dirSize + 1*entrySize
	for i := range icons {
		langIconOffs[i] = cur
		cur += dirSize + entrySize
	}
	langGroupOff := cur
	cur += dirSize + entrySize

	// Leaf IMAGE_RESOURCE_DATA_ENTRY structs
	dataEntryIconOffs := make([]int, len(icons))
	for i := range icons {
		dataEntryIconOffs[i] = cur
		cur += dataSize
	}
	dataEntryGroupOff := cur
	cur += dataSize

	// Raw resource payloads (4-byte aligned)
	payloadIconOffs := make([]int, len(icons))
	for i, b := range icons {
		cur = align4(cur)
		payloadIconOffs[i] = cur
		cur += len(b)
	}
	cur = align4(cur)
	payloadGroupOff := cur
	cur += len(grpData)
	rsrcLen := align4(cur)

	rsrc := make([]byte, rsrcLen)

	writeDir := func(off int, idEntries []resDirEntry) {
		hdr := resDirHeader{NumberOfIdEntries: uint16(len(idEntries))}
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, hdr)
		for _, e := range idEntries {
			_ = binary.Write(&b, binary.LittleEndian, e)
		}
		copy(rsrc[off:], b.Bytes())
	}

	writeDataEntry := func(off, payloadOff, payloadLen int) {
		de := resDataEntry{
			OffsetToData: uint32(payloadOff),
			Size:         uint32(payloadLen),
		}
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, de)
		copy(rsrc[off:], b.Bytes())
	}

	// Level 1: Root
	writeDir(rootOff, []resDirEntry{
		{NameOrID: rtIcon, OffsetToData: 0x80000000 | uint32(typeIconOff)},
		{NameOrID: rtGroupIcon, OffsetToData: 0x80000000 | uint32(typeGroupOff)},
	})

	// Level 2: RT_ICON entries (IDs 1..N)
	iconEntries := make([]resDirEntry, len(icons))
	for i := range icons {
		iconEntries[i] = resDirEntry{
			NameOrID:     uint32(i + 1),
			OffsetToData: 0x80000000 | uint32(langIconOffs[i]),
		}
	}
	writeDir(typeIconOff, iconEntries)

	// Level 2: RT_GROUP_ICON entry (ID 1)
	writeDir(typeGroupOff, []resDirEntry{
		{NameOrID: 1, OffsetToData: 0x80000000 | uint32(langGroupOff)},
	})

	// Level 3: Lang dirs
	for i := range icons {
		writeDir(langIconOffs[i], []resDirEntry{
			{NameOrID: langEnUS, OffsetToData: uint32(dataEntryIconOffs[i])},
		})
	}
	writeDir(langGroupOff, []resDirEntry{
		{NameOrID: langEnUS, OffsetToData: uint32(dataEntryGroupOff)},
	})

	// Data entries + payloads + relocation offsets (first uint32 of each data entry)
	relocOffsets := make([]uint32, 0, len(icons)+1)
	for i, b := range icons {
		writeDataEntry(dataEntryIconOffs[i], payloadIconOffs[i], len(b))
		copy(rsrc[payloadIconOffs[i]:], b)
		relocOffsets = append(relocOffsets, uint32(dataEntryIconOffs[i]))
	}
	writeDataEntry(dataEntryGroupOff, payloadGroupOff, len(grpData))
	copy(rsrc[payloadGroupOff:], grpData)
	relocOffsets = append(relocOffsets, uint32(dataEntryGroupOff))

	// Assemble COFF object
	const (
		coffHdrSize = 20
		secHdrSize  = 40
		relocSize   = 10
		symSize     = 18
		addr32nb    = 3 // IMAGE_REL_AMD64_ADDR32NB
	)
	rawOff := coffHdrSize + secHdrSize
	relocOff := rawOff + len(rsrc)
	symOff := relocOff + len(relocOffsets)*relocSize

	var out bytes.Buffer
	// IMAGE_FILE_HEADER
	_ = binary.Write(&out, binary.LittleEndian, uint16(0x8664)) // Machine: AMD64
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))      // NumberOfSections
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))      // TimeDateStamp
	_ = binary.Write(&out, binary.LittleEndian, uint32(symOff)) // PointerToSymbolTable
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))      // NumberOfSymbols
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))      // SizeOfOptionalHeader
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))      // Characteristics

	// IMAGE_SECTION_HEADER (.rsrc)
	var secName [8]byte
	copy(secName[:], ".rsrc")
	_, _ = out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))                 // VirtualSize
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))                 // VirtualAddress
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrc)))         // SizeOfRawData
	_ = binary.Write(&out, binary.LittleEndian, uint32(rawOff))            // PointerToRawData
	_ = binary.Write(&out, binary.LittleEndian, uint32(relocOff))          // PointerToRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))                 // PointerToLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(relocOffsets))) // NumberOfRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))                 // NumberOfLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x40000040))        // CNT_INITIALIZED_DATA | MEM_READ

	// Section Raw Data
	_, _ = out.Write(rsrc)

	// COFF Relocations
	for _, ro := range relocOffsets {
		_ = binary.Write(&out, binary.LittleEndian, ro)        // VirtualAddress
		_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // SymbolTableIndex (.rsrc section symbol)
		_ = binary.Write(&out, binary.LittleEndian, uint16(addr32nb))
	}

	// COFF Symbol Table (1 symbol: .rsrc static section symbol)
	_, _ = out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&out, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	_ = out.WriteByte(3)                                   // StorageClass: IMAGE_SYM_CLASS_STATIC
	_ = out.WriteByte(0)                                   // NumberOfAuxSymbols

	// COFF String Table (minimum 4-byte length = 4)
	_ = binary.Write(&out, binary.LittleEndian, uint32(4))

	return out.Bytes()
}
