package port

import (
	"bytes"
	"context"
)

// Part is one firmware image and its flash offset.
type Part struct {
	Offset uint32
	Name   string
	Data   []byte
}

// Blank returns a part of size bytes of 0xFF, the erased state of flash.
func Blank(name string, offset, size uint32) Part {
	return Part{Offset: offset, Name: name, Data: bytes.Repeat([]byte{0xFF}, int(size))}
}

// FlashOptions are the esptool settings.
type FlashOptions struct {
	Baud int
	Stub bool
}

// Flasher writes firmware over USB.
type Flasher interface {
	// Ports returns the USB serial ports of TC001 clocks.
	Ports() []string
	Write(ctx context.Context, port string, parts []Part, o FlashOptions) error
}
