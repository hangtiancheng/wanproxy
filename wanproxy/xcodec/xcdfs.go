package xcodec

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

const (
	xcdfsBlockSize            = SegmentLength
	xcdfsXUIDLocal            = 0
	xcdfsXUIDCount            = 1024
	xcdfsRegistryBlocks       = (xcdfsXUIDCount * 16) / xcdfsBlockSize
	xcdfsRegistryBlockEntries = xcdfsBlockSize / 16
	xcdfsEntriesPerIndexBlock = (xcdfsBlockSize - 8) / (2 + 8)
	xcdfsCheckBoundary        = 80
)

type Disk struct {
	mu       sync.Mutex
	file     *os.File
	path     string
	log      *slog.Logger
	refs     int
	writeErr error
	fallback *MemoryCache

	volumeSize  uint64
	diskBlocks  uint64
	indexBlocks uint64

	xuidCaches map[uint16]*DiskCache
	uuidXUID   map[CacheID]uint16

	currentIndexBlock uint64
	indexBlock        []byte
	indexBlockNext    int
	indexBlockCounter uint64
}

type DiskCache struct {
	disk     *Disk
	uuid     CacheID
	xuid     uint16
	hashCode map[uint64]uint64
}

var (
	diskMapMu sync.Mutex
	diskMap   = make(map[string]*Disk)
)

func OpenDisk(path string, size uint64, log *slog.Logger) (*Disk, error) {
	if log == nil {
		log = slog.Default()
	}

	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	} else if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		path = filepath.Join(parent, filepath.Base(path))
	}
	if size > math.MaxInt64 || (size != 0 && size < (xcdfsRegistryBlocks+1+xcdfsEntriesPerIndexBlock)*xcdfsBlockSize) {
		return nil, errors.New("invalid XCDFS volume size")
	}
	diskMapMu.Lock()
	defer diskMapMu.Unlock()
	if d, ok := diskMap[path]; ok {
		if size != 0 && size != d.volumeSize {
			return nil, errors.New("cannot resize an open XCDFS volume")
		}
		d.refs++
		return d, nil
	}

	flags := os.O_RDWR
	if size != 0 {
		flags |= os.O_CREATE
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nil, fmt.Errorf("could not open disk: %w", err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("could not stat disk: %w", err)
	}
	// Different hard-link paths must not create competing writers for the
	// same volume. Resolve by file identity before any truncate or load.
	for _, open := range diskMap {
		other, err := open.file.Stat()
		if err == nil && os.SameFile(st, other) {
			f.Close()
			if size != 0 && uint64(st.Size()) != size {
				return nil, errors.New("cannot resize an open XCDFS volume")
			}
			open.refs++
			return open, nil
		}
	}
	if err := lockVolume(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("could not lock volume: %w", err)
	}
	if size != 0 && st.Mode().IsRegular() {
		if st.Size() != 0 && uint64(st.Size()) != size {
			f.Close()
			return nil, errors.New("cannot resize an existing XCDFS volume")
		}
		if err := f.Truncate(int64(size)); err != nil {
			f.Close()
			return nil, fmt.Errorf("could not truncate/extend disk: %w", err)
		}
	}
	if size == 0 {
		size = uint64(st.Size())
		if size == 0 {
			f.Close()
			return nil, errors.New("could not determine disk size")
		}
	}

	d := &Disk{
		file:       f,
		path:       path,
		refs:       1,
		fallback:   NewMemoryCache(),
		log:        log.With("component", "/xcodec/disk"),
		volumeSize: size,
		diskBlocks: size / xcdfsBlockSize,
		xuidCaches: make(map[uint16]*DiskCache),
		uuidXUID:   make(map[CacheID]uint16),
	}
	if d.diskBlocks < xcdfsRegistryBlocks+1+xcdfsEntriesPerIndexBlock {
		f.Close()
		return nil, errors.New("disk too small for an XCDFS index and data group")
	}
	d.indexBlocks = (d.diskBlocks - xcdfsRegistryBlocks) / (1 + xcdfsEntriesPerIndexBlock)
	if err := d.load(); err != nil {
		f.Close()
		return nil, err
	}
	diskMap[path] = d
	return d, nil
}

func (d *Disk) load() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.log.Debug("opened disk",
		"indexBlocks", d.indexBlocks,
		"blockSize", xcdfsBlockSize,
		"dataBlocks", d.indexBlocks*xcdfsEntriesPerIndexBlock)

	if err := d.registryLoad(); err != nil {
		return fmt.Errorf("could not load registry and cannot recover: %w", err)
	}

	type position struct{ counter, block uint64 }
	var positions []position
	for i := uint64(0); i < d.indexBlocks; i++ {
		counter, err := d.indexReadCounter(i)
		if err != nil {
			return fmt.Errorf("read index %d: %w", i, err)
		}
		if counter == 0 {
			break
		}
		positions = append(positions, position{counter, i})
	}
	sort.Slice(positions, func(i, j int) bool { return positions[i].counter < positions[j].counter })
	d.indexBlockCounter = 1
	for i, pos := range positions {
		if pos.counter < d.indexBlockCounter || pos.counter == math.MaxUint64 {
			return errors.New("invalid XCDFS index counter")
		}
		d.indexBlockCounter = pos.counter + 1
		d.currentIndexBlock = (pos.block + 1) % d.indexBlocks
		if err := d.indexLoadEntries(pos.block, i < xcdfsCheckBoundary || len(positions)-i <= xcdfsCheckBoundary); err != nil {
			return fmt.Errorf("load index %d: %w", pos.block, err)
		}
	}
	if err := d.registryCollect(); err != nil {
		return fmt.Errorf("collect registry: %w", err)
	}
	// Resume a partially committed group without losing its earlier entries.
	if len(positions) > 0 {
		last := positions[len(positions)-1]
		block, err := d.blockRead(d.indexBlockAddress(last.block))
		if err != nil {
			return err
		}
		n := xcdfsEntriesPerIndexBlock
		for n > 0 && binary.LittleEndian.Uint64(block[10*n:10*n+8]) == 0 {
			n--
		}
		if n < xcdfsEntriesPerIndexBlock {
			d.currentIndexBlock = last.block
			d.indexBlockCounter = last.counter
			d.indexBlockNext = n
			d.indexBlock = block[:8+10*n]
			return nil
		}
	}
	d.appendIndexCounter()
	return nil
}

func (d *Disk) appendIndexCounter() {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], d.indexBlockCounter)
	d.indexBlock = append(d.indexBlock[:0], b[:]...)
	d.indexBlockNext = 0
}

func (d *Disk) blockRead(blockno uint64) ([]byte, error) {
	if blockno >= d.diskBlocks {
		return nil, fmt.Errorf("block %d out of range", blockno)
	}
	block := make([]byte, xcdfsBlockSize)
	if _, err := d.file.ReadAt(block, int64(blockno*xcdfsBlockSize)); err != nil {
		return nil, err
	}
	return block, nil
}

func (d *Disk) blockWrite(block []byte, blockno uint64) error {
	if blockno >= d.diskBlocks {
		return fmt.Errorf("block %d out of range", blockno)
	}
	if len(block) != xcdfsBlockSize {
		return fmt.Errorf("block write of %d bytes", len(block))
	}
	_, err := d.file.WriteAt(block, int64(blockno*xcdfsBlockSize))
	return err
}

func (d *Disk) indexBlockAddress(indexBlock uint64) uint64 {
	return xcdfsRegistryBlocks + indexBlock
}

func (d *Disk) dataBlockAddress(indexBlock uint64, entry int) uint64 {
	return xcdfsRegistryBlocks + d.indexBlocks +
		(indexBlock * xcdfsEntriesPerIndexBlock) + uint64(entry)
}

func (d *Disk) registryLoad() error {
	for r := 0; r < xcdfsRegistryBlocks; r++ {
		block, err := d.blockRead(uint64(r))
		if err != nil {
			return fmt.Errorf("could not read registry block for loading: %w", err)
		}
		for i := 0; i < xcdfsRegistryBlockEntries; i++ {
			xuid := uint16(r*xcdfsRegistryBlockEntries + i)
			var uuid CacheID
			copy(uuid[:], block[i*16:(i+1)*16])
			if uuid == (CacheID{}) {
				continue
			}
			if _, dup := d.uuidXUID[uuid]; dup {
				d.log.Error("duplicate XUID in registry", "xuid", xuid)
				continue
			}
			cache := &DiskCache{disk: d, uuid: uuid, xuid: xuid, hashCode: make(map[uint64]uint64)}
			d.xuidCaches[xuid] = cache
			d.uuidXUID[uuid] = xuid
		}
	}

	if d.xuidCaches[xcdfsXUIDLocal] == nil {
		if len(d.xuidCaches) != 0 {
			return errors.New("XCDFS registry has peer namespaces but no local identity")
		}
		var uuid CacheID
		if _, err := rand.Read(uuid[:]); err != nil {
			return fmt.Errorf("could not generate local UUID: %w", err)
		}
		if err := d.registryWrite(xcdfsXUIDLocal, uuid); err != nil {
			return fmt.Errorf("failed to write registry update for local UUID: %w", err)
		}
		cache := &DiskCache{disk: d, uuid: uuid, xuid: xcdfsXUIDLocal, hashCode: make(map[uint64]uint64)}
		d.xuidCaches[xcdfsXUIDLocal] = cache
		d.uuidXUID[uuid] = xcdfsXUIDLocal
	}
	d.log.Info("disk local UUID", "uuid", fmt.Sprintf("%x", d.xuidCaches[xcdfsXUIDLocal].uuid))
	return nil
}

func (d *Disk) registryWrite(xuid uint16, uuid CacheID) error {
	if xuid >= xcdfsXUIDCount {
		return fmt.Errorf("xuid %d out of range", xuid)
	}
	blockno := uint64(xuid / xcdfsRegistryBlockEntries)
	block, err := d.blockRead(blockno)
	if err != nil {
		return fmt.Errorf("could not read registry block for update: %w", err)
	}
	off := int(xuid%xcdfsRegistryBlockEntries) * 16
	copy(block[off:off+16], uuid[:])
	if err := d.blockWrite(block, blockno); err != nil {
		return fmt.Errorf("failed to write registry update: %w", err)
	}
	return nil
}

func (d *Disk) registryCollect() error {
	for xuid := uint16(0); xuid < xcdfsXUIDCount; xuid++ {
		cache, ok := d.xuidCaches[xuid]
		if !ok {
			continue
		}
		if len(cache.hashCode) > 0 {
			d.log.Debug("xuid has entries", "xuid", xuid, "entries", len(cache.hashCode))
			continue
		}
		if xuid == xcdfsXUIDLocal {
			continue
		}
		d.log.Info("xuid has no associated entries; removing entry", "xuid", xuid)
		if err := d.registryWrite(xuid, CacheID{}); err != nil {
			return fmt.Errorf("could not clear unused XUID #%d: %w", xuid, err)
		}
		delete(d.uuidXUID, cache.uuid)
		delete(d.xuidCaches, xuid)
	}
	return nil
}

func (d *Disk) indexReadCounter(indexBlock uint64) (uint64, error) {
	block, err := d.blockRead(d.indexBlockAddress(indexBlock))
	if err != nil {
		return 0, fmt.Errorf("could not read index: %w", err)
	}
	return binary.LittleEndian.Uint64(block[:8]), nil
}

func (d *Disk) indexLoadEntries(indexBlock uint64, check bool) error {
	block, err := d.blockRead(d.indexBlockAddress(indexBlock))
	if err != nil {
		return fmt.Errorf("could not read index to be loaded: %w", err)
	}
	counter := binary.LittleEndian.Uint64(block[:8])
	if counter == 0 {
		return errors.New("block became free during index load")
	}

	for i := 0; i < xcdfsEntriesPerIndexBlock; i++ {
		off := 8 + i*10
		xuid := binary.LittleEndian.Uint16(block[off : off+2])
		hash := binary.LittleEndian.Uint64(block[off+2 : off+10])
		if hash == 0 {
			continue
		}
		cache, ok := d.xuidCaches[xuid]
		if !ok {
			if xuid != 0 {
				d.log.Info("bogus XUID found in index block", "xuid", xuid)
			}
			continue
		}
		if _, exists := cache.hashCode[hash]; exists {
			d.log.Info("replacing previous cache entry")
			delete(cache.hashCode, hash)
		}

		offset := d.dataBlockAddress(indexBlock, i)
		if check {
			seg, err := d.blockRead(offset)
			if err != nil {
				return fmt.Errorf("could not read data entry for check: %w", err)
			}
			if HashSegment(seg) != hash {
				d.log.Info("removing invalid cache entry during check")
				continue
			}
		}
		cache.hashCode[hash] = offset
	}
	return nil
}

func (d *Disk) indexInvalidateEntries(indexBlock uint64) error {
	block, err := d.blockRead(d.indexBlockAddress(indexBlock))
	if err != nil {
		return fmt.Errorf("could not read index to be invalidated: %w", err)
	}
	if binary.LittleEndian.Uint64(block[:8]) == 0 {
		d.log.Debug("skipping invalidate for free index")
		return nil
	}
	for i := 0; i < xcdfsEntriesPerIndexBlock; i++ {
		off := 8 + i*10
		xuid := binary.LittleEndian.Uint16(block[off : off+2])
		hash := binary.LittleEndian.Uint64(block[off+2 : off+10])
		if hash == 0 {
			continue
		}
		cache, ok := d.xuidCaches[xuid]
		if !ok {
			continue
		}
		offset, ok := cache.hashCode[hash]
		if !ok {
			d.log.Debug("skipping invalidate for absent hash")
			continue
		}
		if offset != d.dataBlockAddress(indexBlock, i) {
			d.log.Debug("skipping invalidate for old, inactive hash")
			continue
		}
		delete(cache.hashCode, hash)
	}
	return nil
}

func (d *Disk) enter(cache *DiskCache, hash uint64, seg []byte) (err error) {
	if d.writeErr != nil {
		return d.writeErr
	}
	defer func() {
		if err != nil {
			d.writeErr = err
		}
	}()
	// Keep a full group readable until we actually reuse its data slots.
	if d.indexBlockNext == 0 {
		if err := d.indexInvalidateEntries(d.currentIndexBlock); err != nil {
			return err
		}
	}
	var entry [10]byte
	binary.LittleEndian.PutUint16(entry[:2], cache.xuid)
	binary.LittleEndian.PutUint64(entry[2:], hash)
	offset := d.dataBlockAddress(d.currentIndexBlock, d.indexBlockNext)
	if err := d.blockWrite(seg, offset); err != nil {
		return fmt.Errorf("could not write data segment: %w", err)
	}
	d.indexBlock = append(d.indexBlock, entry[:]...)
	cache.hashCode[hash] = offset

	d.indexBlockNext++
	if d.indexBlockNext == xcdfsEntriesPerIndexBlock {
		d.log.Debug("filled index block; writing to disk")
		if len(d.indexBlock) != xcdfsBlockSize {
			d.indexBlock = d.indexBlock[:xcdfsBlockSize]
		}
		if err := d.blockWrite(d.indexBlock, d.indexBlockAddress(d.currentIndexBlock)); err != nil {
			return fmt.Errorf("failed to write index block update; expect inconsistency: %w", err)
		}

		d.currentIndexBlock++
		if d.currentIndexBlock == d.indexBlocks {
			d.currentIndexBlock = 0
		}
		d.indexBlockCounter++
		if d.indexBlockCounter == 0 {
			d.indexBlockCounter = 1
		}
		d.appendIndexCounter()
	}
	return nil
}

func (d *Disk) lookup(cache *DiskCache, hash uint64) []byte {
	offset, ok := cache.hashCode[hash]
	if !ok {
		return nil
	}
	seg, err := d.blockRead(offset)
	if err != nil {
		d.log.Error("could not read segment from disk; removing index entry", "error", err)
		delete(cache.hashCode, hash)
		return nil
	}
	if HashSegment(seg) != hash {
		d.log.Error("hash mismatch on disk; removing index entry")
		delete(cache.hashCode, hash)
		return nil
	}
	return seg
}

func (d *Disk) connect(uuid CacheID) (*DiskCache, error) {
	if uuid == (CacheID{}) {
		return nil, errors.New("XCDFS: zero cache identity is reserved")
	}
	if xuid, ok := d.uuidXUID[uuid]; ok {
		return d.xuidCaches[xuid], nil
	}

	xuid, err := d.allocXUID()
	if err != nil {
		return nil, err
	}
	if err := d.registryWrite(xuid, uuid); err != nil {
		return nil, fmt.Errorf("failed to write registry update for new UUID: %w", err)
	}
	cache := &DiskCache{disk: d, uuid: uuid, xuid: xuid, hashCode: make(map[uint64]uint64)}
	d.xuidCaches[xuid] = cache
	d.uuidXUID[uuid] = xuid
	return cache, nil
}

func (d *Disk) allocXUID() (uint16, error) {
	find := func() uint16 {
		for xuid := uint16(0); xuid < xcdfsXUIDCount; xuid++ {
			if _, ok := d.xuidCaches[xuid]; !ok {
				return xuid
			}
		}
		return xcdfsXUIDCount
	}
	xuid := find()
	if xuid == xcdfsXUIDCount {
		return 0, errors.New("exhausted XUIDs for disk; cannot connect new UUID")
	}
	return xuid, nil
}

func (d *Disk) Local() *DiskCache {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.xuidCaches[xcdfsXUIDLocal]
}

func (d *Disk) Connect(uuid CacheID) (*DiskCache, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.connect(uuid)
}

func (d *Disk) Path() string { return d.path }

func (d *Disk) Close() error {
	diskMapMu.Lock()
	defer diskMapMu.Unlock()
	if d.refs == 0 {
		return nil
	}
	d.refs--
	if d.refs > 0 {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(diskMap, d.path)
	return errors.Join(d.syncLocked(), d.file.Close())
}

func (d *Disk) Sync() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.syncLocked()
}

func (d *Disk) syncLocked() error {
	if d.writeErr != nil {
		return d.writeErr
	}
	if d.indexBlockNext > 0 {
		block := make([]byte, xcdfsBlockSize)
		copy(block, d.indexBlock)
		if err := d.blockWrite(block, d.indexBlockAddress(d.currentIndexBlock)); err != nil {
			return err
		}
	}
	return d.file.Sync()
}

func (c *DiskCache) Lookup(hash uint64) []byte {
	d := c.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.lookup(c, hash)
}

func (c *DiskCache) Enter(hash uint64, segment []byte) {
	if len(segment) != SegmentLength {
		panic("xcodec: cache segment must be exactly 2048 bytes")
	}
	d := c.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.enter(c, hash, segment); err != nil {
		d.log.Error("enter failed", "error", err)
	}
}

func (c *DiskCache) Replace(hash uint64, segment []byte) {
	if len(segment) != SegmentLength {
		panic("xcodec: cache segment must be exactly 2048 bytes")
	}
	d := c.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(c.hashCode, hash)
	if err := d.enter(c, hash, segment); err != nil {
		d.log.Error("replace failed", "error", err)
	}
}

func (c *DiskCache) Touch(hash uint64, segment []byte) {
	d := c.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := c.hashCode[hash]; ok {
		return
	}
	if len(segment) != SegmentLength {
		return
	}
	if err := d.enter(c, hash, segment); err != nil {
		d.log.Error("touch failed", "error", err)
	}
}

func (c *DiskCache) Has(hash uint64) bool {
	d := c.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := c.hashCode[hash]
	return ok
}

func (c *DiskCache) Size() int {
	d := c.disk
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(c.hashCode)
}

func (c *DiskCache) OutOfBand() bool { return false }

func (c *DiskCache) Connect(id CacheID) Cache {
	cache, err := c.disk.Connect(id)
	if err != nil {
		return c.disk.fallback.Connect(id)
	}
	return cache
}

func (c *DiskCache) ID() CacheID { return c.uuid }

var _ Cache = (*DiskCache)(nil)
var _ io.Closer = (*Disk)(nil)
