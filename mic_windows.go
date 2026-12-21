package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var winmm = windows.NewLazySystemDLL("winmm.dll")

type waveCaps struct {
	Manufacturer, Product uint16
	Version               uint32
	Name                  [32]uint16
	Formats               uint32
	Channels, Reserved    uint16
}

// Prefer endpoint IDs over enumeration positions, which change when USB
// devices reconnect. WinMM's legacy names are truncated to 31 characters.
func microphones() []microphone {
	message := winmm.NewProc("waveInMessage")
	caps := winmm.NewProc("waveInGetDevCapsW")
	count, _, _ := winmm.NewProc("waveInGetNumDevs").Call()
	var preferred, flags uint32
	ok, _, _ := message.Call(0xffffffff, 0x2015, uintptr(unsafe.Pointer(&preferred)), uintptr(unsafe.Pointer(&flags)))
	devices := []microphone{}
	for i := uintptr(0); i < count; i++ {
		var info waveCaps
		if code, _, _ := caps.Call(i, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info)); code != 0 {
			continue
		}
		name := windows.UTF16ToString(info.Name[:])
		id := fmt.Sprintf("wave-%d-%s", i, name)
		var endpoint [512]uint16
		if code, _, _ := message.Call(i, 0x811, uintptr(unsafe.Pointer(&endpoint[0])), unsafe.Sizeof(endpoint)); code == 0 && endpoint[0] != 0 {
			id = windows.UTF16ToString(endpoint[:])
			if pos := strings.LastIndex(id, ".{"); pos >= 0 {
				key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\MMDevices\Audio\Capture\`+id[pos+1:]+`\Properties`, registry.QUERY_VALUE)
				if err == nil {
					if full, _, err := key.GetStringValue("{a45c254e-df1c-4efd-8020-67d146a850e0},14"); err == nil && full != "" {
						name = full
					}
					key.Close()
				}
			}
		}
		devices = append(devices, microphone{id, name, ok == 0 && uint32(i) == preferred, uint32(i)})
	}
	labelMicrophones(devices)
	return devices
}

type waveHeader struct {
	Data             *int16
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}
type pcmFormat struct {
	Tag, Channels          uint16
	Rate, BytesPerSecond   uint32
	Alignment, Bits, Extra uint16
}

// WaveIn owns queued buffers until the event signals WHDR_DONE or reset.
// 40 ms per buffer keeps dictation responsive. No samples touch disk.
func recordPCM(ctx context.Context, p voiceRequest, dst io.Writer, emit func(string, string)) error {
	devices := microphones()
	device, err := selectMicrophone(devices, p.Microphone)
	// Some drivers support the Windows mapper without exposing a preferred ID.
	if err != nil && p.Microphone == "" && len(devices) > 0 {
		device = microphone{Name: "Windows default", index: 0xffffffff}
		err = nil
	}
	if err != nil {
		return err
	}
	ready, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ready)
	var handle uintptr
	format := pcmFormat{1, 1, 16000, 32000, 2, 16, 0}
	result, _, _ := winmm.NewProc("waveInOpen").Call(uintptr(unsafe.Pointer(&handle)), uintptr(device.index), uintptr(unsafe.Pointer(&format)), uintptr(ready), 0, 0x50000)
	if result != 0 {
		return errors.New("Cannot open " + device.Name + ". Check Windows microphone access or close apps using it exclusively.")
	}
	defer winmm.NewProc("waveInClose").Call(handle)
	var actual uint32
	if code, _, _ := winmm.NewProc("waveInGetID").Call(handle, uintptr(unsafe.Pointer(&actual))); code == 0 {
		if p.Microphone != "" && device.index != actual {
			return errors.New("Audio device changed. Refresh microphones and try again.")
		}
		for _, d := range devices {
			if d.index == actual {
				device = d
				break
			}
		}
	}
	const buffers = 12
	var data [buffers][640]int16
	var headers [buffers]waveHeader
	var pins runtime.Pinner
	pins.Pin(&data)
	pins.Pin(&headers)
	defer pins.Unpin()
	prepared := 0
	defer func() {
		winmm.NewProc("waveInReset").Call(handle)
		for i := 0; i < prepared; i++ {
			winmm.NewProc("waveInUnprepareHeader").Call(handle, uintptr(unsafe.Pointer(&headers[i])), unsafe.Sizeof(headers[i]))
		}
	}()
	add := winmm.NewProc("waveInAddBuffer")
	prepare := winmm.NewProc("waveInPrepareHeader")
	queue := func(h *waveHeader) error {
		h.Recorded = 0
		if r, _, _ := add.Call(handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); r != 0 {
			return errors.New("Microphone disconnected. Check Echo Core.")
		}
		return nil
	}
	for i := range headers {
		h := &headers[i]
		h.Data = &data[i][0]
		h.Length = uint32(unsafe.Sizeof(data[i]))
		if r, _, _ := prepare.Call(handle, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); r != 0 {
			return errors.New("Could not prepare microphone.")
		}
		prepared++
		if err := queue(h); err != nil {
			return err
		}
	}
	if r, _, _ := winmm.NewProc("waveInStart").Call(handle); r != 0 {
		return errors.New("Microphone could not start.")
	}
	emit("input", device.Name)
	next, peak := 0, 0
	last, level := time.Now(), time.Now()
	for ctx.Err() == nil {
		_, err := windows.WaitForSingleObject(ready, 100)
		if err != nil {
			return err
		}
		if time.Since(last) > 3*time.Second {
			return errors.New("Microphone stopped sending audio. Check the connection.")
		}
		for headers[next].Flags&1 != 0 && ctx.Err() == nil {
			h := &headers[next]
			n := min(len(data[next]), int(h.Recorded)/2)
			if n > 0 {
				last = time.Now()
				peak = max(peak, amplify(data[next][:n], p.Gain))
				if time.Since(level) >= 90*time.Millisecond {
					emit("level", strconv.Itoa(peak))
					peak = 0
					level = last
				}
				if dst != nil {
					if _, err := dst.Write(unsafe.Slice((*byte)(unsafe.Pointer(h.Data)), n*2)); err != nil {
						return err
					}
				}
			}
			if err := queue(h); err != nil {
				return err
			}
			next = (next + 1) % buffers
		}
	}
	return nil
}
