package util

import (
	"fmt"
)

type ByteFormat uint64

const (
	B  ByteFormat = 1
	KB            = B << 10
	MB            = KB << 10
	GB            = MB << 10
	TB            = GB << 10
	PB            = TB << 10
	EB            = PB << 10
)

func (b ByteFormat) Bytes() uint64 {
	return uint64(b)
}

func (b ByteFormat) KBytes() float64 {
	v := b / KB
	r := b % KB
	return float64(v) + float64(r)/float64(KB)
}

func (b ByteFormat) MBytes() float64 {
	v := b / MB
	r := b % MB
	return float64(v) + float64(r)/float64(MB)
}

func (b ByteFormat) GBytes() float64 {
	v := b / GB
	r := b % GB
	return float64(v) + float64(r)/float64(GB)
}

func (b ByteFormat) TBytes() float64 {
	v := b / TB
	r := b % TB
	return float64(v) + float64(r)/float64(TB)
}

func (b ByteFormat) PBytes() float64 {
	v := b / PB
	r := b % PB
	return float64(v) + float64(r)/float64(PB)
}

func (b ByteFormat) EBytes() float64 {
	v := b / EB
	r := b % EB
	return float64(v) + float64(r)/float64(EB)
}

func (b ByteFormat) String() string {
	switch {
	case b > EB:
		return fmt.Sprintf("%.2fEB", b.EBytes())
	case b > PB:
		return fmt.Sprintf("%.2fPB", b.PBytes())
	case b > TB:
		return fmt.Sprintf("%.2fTB", b.TBytes())
	case b > GB:
		return fmt.Sprintf("%.2fGB", b.GBytes())
	case b > MB:
		return fmt.Sprintf("%.2fMB", b.MBytes())
	case b > KB:
		return fmt.Sprintf("%.2fKB", b.KBytes())
	default:
		return fmt.Sprintf("%dB", b)
	}
}
