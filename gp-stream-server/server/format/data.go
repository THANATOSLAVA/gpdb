package format

import (
	"sync"
)

const (
	// MaxFDataLength limits the maximum buffer to put back in the pool.
	// See https://golang.org/issue/23199
	MaxFDataLength = 64 << 10
)

var (
	defaultFPool *FPool
)

// FPool is used to store format data and is reused with sync.Pool to avoid allocations.
type FPool struct {
	pool sync.Pool
}

// NewFPool return a new *FPool of FData
func NewFPool() *FPool {
	return &FPool{
		pool: sync.Pool{
			New: func() interface{} {
				return new(FData)
			},
		},
	}
}

// Get return a FData with fpool prefix
func (fp *FPool) Get() *FData {
	fdata := fp.pool.Get().(*FData)
	if nil == fdata.belongsTo {
		fdata.belongsTo = fp
	}
	return fdata
}

// Use simple []byte instead of bytes.Buffer to avoid large dependency.
type buffer []byte

func (b *buffer) write(p []byte) {
	*b = append(*b, p...)
}

func (b *buffer) bytes() []byte {
	return *b
}

// FData is the standard format data
type FData struct {
	buf       buffer
	info      string
	belongsTo *FPool
}

// Write behaviours like buffer.Write, but return the format itself since the byte.Write returned err is always nil
func (fd *FData) Write(p []byte) *FData {
	fd.buf.write(p)
	return fd
}

// Bytes return []byte data
func (fd *FData) Bytes() []byte {
	return fd.buf.bytes()
}

// Len return the length of []byte data
func (fd *FData) Len() int {
	return len(fd.buf)
}

// Free puts fdata back into the pool for future use.
// you must call Free() only when you no longer need the data.
func (fd *FData) Free() {
	fd.info = ""
	if cap(fd.buf) > MaxFDataLength {
		fd.belongsTo = nil
		return
	}
	if nil != fd.belongsTo {
		fd.buf = fd.buf[:0]
		fd.belongsTo.pool.Put(fd)
	}
}

func (fd *FData) Info() string {
	return fd.info
}

// NewTestFData returns a new FData from the default fpool in the package.
// Usually you should get a FData by the yourFPoll.Get() functon.
// this function is only used to getting a FData quickly for test.
func NewTestFData(buf []byte) *FData {
	return NewTestFDataWithInfo(buf, "")
}

func NewTestFDataWithInfo(buf []byte, info string) *FData {
	fdata := defaultFPool.Get()
	fdata.Write(buf)
	fdata.info = info
	return fdata
}

func init() {
	defaultFPool = NewFPool()
}
