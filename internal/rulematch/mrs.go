package rulematch

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"net/netip"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/klauspost/compress/zstd"
)

var mrsMagicBytes = [4]byte{'M', 'R', 'S', 1}

const (
	mrsBehaviorDomain byte = 0
	mrsBehaviorIPCIDR byte = 1

	mrsComplexWildcardByte byte = '+'
	mrsWildcardByte        byte = '*'
	mrsDomainStepByte      byte = '.'
)

type MrsDomainSet struct {
	count       int
	leaves      []uint64
	labelBitmap []uint64
	labels      []byte
	onesPrefix  []int32
}

type ipRange16 struct {
	from [16]byte
	to   [16]byte
}

type MrsIPCidrSet struct {
	count  int
	ranges []ipRange16
}

func openMrsReader(buf []byte, expectedBehavior byte) (*zstd.Decoder, int, error) {
	dec, err := zstd.NewReader(bytes.NewReader(buf))
	if err != nil {
		return nil, 0, fmt.Errorf("zstd open failed: %w", err)
	}

	var header [4]byte
	if _, err := io.ReadFull(dec, header[:]); err != nil {
		dec.Close()
		return nil, 0, fmt.Errorf("read mrs header: %w", err)
	}
	if header != mrsMagicBytes {
		dec.Close()
		return nil, 0, errors.New("invalid MRS magic header")
	}

	var behavior [1]byte
	if _, err := io.ReadFull(dec, behavior[:]); err != nil {
		dec.Close()
		return nil, 0, fmt.Errorf("read mrs behavior: %w", err)
	}
	if behavior[0] != expectedBehavior {
		dec.Close()
		return nil, 0, fmt.Errorf("unexpected MRS behavior byte %d (want %d)", behavior[0], expectedBehavior)
	}

	var count int64
	if err := binary.Read(dec, binary.BigEndian, &count); err != nil {
		dec.Close()
		return nil, 0, fmt.Errorf("read mrs count: %w", err)
	}

	var extraLen int64
	if err := binary.Read(dec, binary.BigEndian, &extraLen); err != nil {
		dec.Close()
		return nil, 0, fmt.Errorf("read mrs extra length: %w", err)
	}
	if extraLen < 0 || extraLen > 16<<20 {
		dec.Close()
		return nil, 0, fmt.Errorf("invalid mrs extra length %d", extraLen)
	}
	if extraLen > 0 {
		if _, err := io.CopyN(io.Discard, dec, extraLen); err != nil {
			dec.Close()
			return nil, 0, fmt.Errorf("skip mrs extra: %w", err)
		}
	}

	return dec, int(count), nil
}

func DecodeMrsDomainSet(buf []byte) (*MrsDomainSet, error) {
	dec, count, err := openMrsReader(buf, mrsBehaviorDomain)
	if err != nil {
		return nil, err
	}
	defer dec.Close()

	var version [1]byte
	if _, err := io.ReadFull(dec, version[:]); err != nil {
		return nil, err
	}
	if version[0] != 1 {
		return nil, fmt.Errorf("unsupported domain set version %d", version[0])
	}

	readUint64Slice := func() ([]uint64, error) {
		var length int64
		if err := binary.Read(dec, binary.BigEndian, &length); err != nil {
			return nil, err
		}
		if length < 1 || length > 32<<20 {
			return nil, fmt.Errorf("invalid slice length %d", length)
		}
		out := make([]uint64, length)
		if err := binary.Read(dec, binary.BigEndian, out); err != nil {
			return nil, err
		}
		return out, nil
	}

	leaves, err := readUint64Slice()
	if err != nil {
		return nil, err
	}
	labelBitmap, err := readUint64Slice()
	if err != nil {
		return nil, err
	}

	var labelsLen int64
	if err := binary.Read(dec, binary.BigEndian, &labelsLen); err != nil {
		return nil, err
	}
	if labelsLen < 1 || labelsLen > 128<<20 {
		return nil, fmt.Errorf("invalid labels length %d", labelsLen)
	}
	labels := make([]byte, labelsLen)
	if _, err := io.ReadFull(dec, labels); err != nil {
		return nil, err
	}

	ds := &MrsDomainSet{
		count:       count,
		leaves:      leaves,
		labelBitmap: labelBitmap,
		labels:      labels,
	}
	ds.buildIndex()
	return ds, nil
}

func (ds *MrsDomainSet) buildIndex() {
	ds.onesPrefix = make([]int32, len(ds.labelBitmap)+1)
	var acc int32
	for i, w := range ds.labelBitmap {
		ds.onesPrefix[i] = acc
		acc += int32(bits.OnesCount64(w))
	}
	ds.onesPrefix[len(ds.labelBitmap)] = acc
}

func (ds *MrsDomainSet) getBit(bm []uint64, i int) uint64 {
	if i < 0 || (i>>6) >= len(bm) {
		return 1
	}
	return bm[i>>6] & (uint64(1) << uint(i&63))
}

func (ds *MrsDomainSet) rank1(i int) int {
	if i <= 0 {
		return 0
	}
	w := i >> 6
	if w >= len(ds.labelBitmap) {
		return int(ds.onesPrefix[len(ds.labelBitmap)])
	}
	mask := (uint64(1) << uint(i&63)) - 1
	return int(ds.onesPrefix[w]) + bits.OnesCount64(ds.labelBitmap[w]&mask)
}

func (ds *MrsDomainSet) countZeros(i int) int {
	return i - ds.rank1(i)
}

// selectIthOne returns the 0-based bit position of the i-th (0-indexed) 1-bit in labelBitmap.
func (ds *MrsDomainSet) selectIthOne(i int) int {
	if i < 0 || len(ds.labelBitmap) == 0 {
		return 0
	}
	target := int32(i)
	if target >= ds.onesPrefix[len(ds.labelBitmap)] {
		return len(ds.labelBitmap) * 64
	}
	// Binary search for largest w such that onesPrefix[w] <= target.
	lo, hi := 0, len(ds.labelBitmap)-1
	for lo < hi {
		mid := (lo + hi + 1) >> 1
		if ds.onesPrefix[mid] <= target {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	rem := int(target - ds.onesPrefix[lo])
	word := ds.labelBitmap[lo]
	for k := 0; k < rem; k++ {
		word &= word - 1
	}
	return (lo << 6) + bits.TrailingZeros64(word)
}

func revLowerAt(key string, i int) byte {
	c := key[len(key)-1-i]
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	return c
}

func reverseRunes(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func reverseBytes(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		b[i] = s[len(s)-1-i]
	}
	return string(b)
}

// Has matches a domain name using the exact LOUDS succinct trie traversal used by Mihomo's DomainSet.
func (ds *MrsDomainSet) Has(key string) bool {
	if ds == nil || key == "" || len(ds.labels) == 0 || len(ds.labelBitmap) == 0 {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] >= utf8.RuneSelf {
			key = reverseBytes(strings.ToLower(reverseRunes(key)))
			break
		}
	}

	nodeID, bmIdx := 0, 0
	type wildcardCursor struct {
		bmIdx, index int
	}
	var stack []wildcardCursor

	for i := 0; i < len(key); i++ {
	RESTART:
		c := revLowerAt(key, i)
		for ; ; bmIdx++ {
			if ds.getBit(ds.labelBitmap, bmIdx) != 0 {
				for len(stack) > 0 {
					cursor := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					nextNodeID := ds.countZeros(cursor.bmIdx + 1)
					j := cursor.index
					for ; j < len(key) && revLowerAt(key, j) != mrsDomainStepByte; j++ {
					}
					if j == len(key) {
						if ds.getBit(ds.leaves, nextNodeID) != 0 {
							return true
						}
						continue
					}
					nextBmIdx := ds.selectIthOne(nextNodeID-1) + 1
					for ; ds.getBit(ds.labelBitmap, nextBmIdx) == 0; nextBmIdx++ {
						lblIdx := nextBmIdx - nextNodeID
						if lblIdx >= 0 && lblIdx < len(ds.labels) && ds.labels[lblIdx] == mrsDomainStepByte {
							bmIdx = nextBmIdx
							nodeID = nextNodeID
							i = j
							goto RESTART
						}
					}
				}
				return false
			}
			lblIdx := bmIdx - nodeID
			if lblIdx < 0 || lblIdx >= len(ds.labels) {
				return false
			}
			lbl := ds.labels[lblIdx]
			if lbl == mrsComplexWildcardByte {
				return true
			} else if lbl == mrsWildcardByte {
				stack = append(stack, wildcardCursor{bmIdx: bmIdx, index: i})
			} else if lbl == c {
				break
			}
		}

		nodeID = bmIdx - nodeID + 1
		if i == len(key)-1 {
			if ds.getBit(ds.leaves, nodeID) != 0 {
				return true
			}
			if len(stack) == 0 {
				return false
			}
			bmIdx = ds.selectIthOne(nodeID)
			goto RESTART
		}
		bmIdx = ds.selectIthOne(nodeID-1) + 1
	}

	return ds.getBit(ds.leaves, nodeID) != 0
}

func DecodeMrsIPCidrSet(buf []byte) (*MrsIPCidrSet, error) {
	dec, count, err := openMrsReader(buf, mrsBehaviorIPCIDR)
	if err != nil {
		return nil, err
	}
	defer dec.Close()

	var version [1]byte
	if _, err := io.ReadFull(dec, version[:]); err != nil {
		return nil, err
	}
	if version[0] != 1 {
		return nil, fmt.Errorf("unsupported ipcidr set version %d", version[0])
	}

	var length int64
	if err := binary.Read(dec, binary.BigEndian, &length); err != nil {
		return nil, err
	}
	if length < 1 || length > 16<<20 {
		return nil, fmt.Errorf("invalid ipcidr length %d", length)
	}

	ranges := make([]ipRange16, length)
	for i := int64(0); i < length; i++ {
		if _, err := io.ReadFull(dec, ranges[i].from[:]); err != nil {
			return nil, err
		}
		if _, err := io.ReadFull(dec, ranges[i].to[:]); err != nil {
			return nil, err
		}
	}

	return &MrsIPCidrSet{
		count:  count,
		ranges: ranges,
	}, nil
}

func compareIP16(a, b [16]byte) int {
	return bytes.Compare(a[:], b[:])
}

func (s *MrsIPCidrSet) Contains(addr netip.Addr) (bool, string) {
	if s == nil || len(s.ranges) == 0 || !addr.IsValid() {
		return false, ""
	}
	key := addr.Unmap().As16()
	idx := sort.Search(len(s.ranges), func(i int) bool {
		return compareIP16(s.ranges[i].to, key) >= 0
	})
	if idx < len(s.ranges) && compareIP16(s.ranges[idx].from, key) <= 0 && compareIP16(key, s.ranges[idx].to) <= 0 {
		from := netip.AddrFrom16(s.ranges[idx].from).Unmap()
		to := netip.AddrFrom16(s.ranges[idx].to).Unmap()
		if from == to {
			return true, from.String()
		}
		return true, from.String() + "-" + to.String()
	}
	return false, ""
}
