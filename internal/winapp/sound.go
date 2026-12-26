//go:build windows

package winapp

import (
	"bytes"
	"encoding/binary"
	"math"
	"unsafe"
)

var clickWav = makeClick()

// makeClick builds a very short, quiet two-tone blip (16-bit mono WAV).
func makeClick() []byte {
	const rate = 22050
	const ms = 55
	n := rate * ms / 1000
	var pcm bytes.Buffer
	for i := 0; i < n; i++ {
		t := float64(i) / rate
		f := 1046.5
		if i > n/2 {
			f = 1318.5
		}
		env := math.Sin(math.Pi * float64(i) / float64(n)) // fade in and out
		v := 0.12 * env * math.Sin(2*math.Pi*f*t)
		_ = binary.Write(&pcm, binary.LittleEndian, int16(v*32767))
	}
	var w bytes.Buffer
	w.WriteString("RIFF")
	_ = binary.Write(&w, binary.LittleEndian, uint32(36+pcm.Len()))
	w.WriteString("WAVEfmt ")
	_ = binary.Write(&w, binary.LittleEndian, uint32(16))
	_ = binary.Write(&w, binary.LittleEndian, uint16(1))
	_ = binary.Write(&w, binary.LittleEndian, uint16(1))
	_ = binary.Write(&w, binary.LittleEndian, uint32(rate))
	_ = binary.Write(&w, binary.LittleEndian, uint32(rate*2))
	_ = binary.Write(&w, binary.LittleEndian, uint16(2))
	_ = binary.Write(&w, binary.LittleEndian, uint16(16))
	w.WriteString("data")
	_ = binary.Write(&w, binary.LittleEndian, uint32(pcm.Len()))
	w.Write(pcm.Bytes())
	return w.Bytes()
}

func playClick() {
	pPlaySound.Call(uintptr(unsafe.Pointer(&clickWav[0])), 0, sndMemory|sndAsync|sndNoDefault)
}
