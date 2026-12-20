package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type gpuInfo struct {
	Name   string
	VRAM   uint64
	Vendor uint32
}
type volumeInfo struct {
	Drive, Media, Label, Folder string
	Fixed                       bool
	Free, Total                 uint64
	Known                       bool
}
type machine struct {
	CPU            string
	Threads        int
	RAM, Available uint64
	GPUs           []gpuInfo
	Drives         []volumeInfo
	ModelDrive     string
}

// DXGI 1.1 uses pointer-sized memory counters, unlike the 32-bit
// Win32_VideoController.AdapterRAM property. Never count shared RAM as VRAM.
type dxFactory struct{ VTable *[13]uintptr }
type dxAdapter struct{ VTable *[11]uintptr }
type adapterDesc1 struct {
	Description                                   [128]uint16
	VendorID, DeviceID, SubSysID, Revision        uint32
	DedicatedVideo, DedicatedSystem, SharedSystem uintptr
	Luid                                          windows.LUID
	Flags                                         uint32
}

func graphics() []gpuInfo {
	out := []gpuInfo{}
	create := windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	if create.Find() != nil {
		return out
	}
	iid := windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	var factory *dxFactory
	hr, _, _ := create.Call(uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 || factory == nil {
		return out
	}
	defer syscall.SyscallN(factory.VTable[2], uintptr(unsafe.Pointer(factory)))
	for i := uintptr(0); i < 32; i++ {
		var adapter *dxAdapter
		hr, _, _ = syscall.SyscallN(factory.VTable[12], uintptr(unsafe.Pointer(factory)), i, uintptr(unsafe.Pointer(&adapter)))
		if int32(hr) < 0 || adapter == nil {
			break
		}
		var d adapterDesc1
		hr, _, _ = syscall.SyscallN(adapter.VTable[10], uintptr(unsafe.Pointer(adapter)), uintptr(unsafe.Pointer(&d)))
		syscall.SyscallN(adapter.VTable[2], uintptr(unsafe.Pointer(adapter)))
		if int32(hr) < 0 || d.Flags&2 != 0 {
			continue
		}
		out = append(out, gpuInfo{windows.UTF16ToString(d.Description[:]), uint64(d.DedicatedVideo), d.VendorID})
	}
	return out
}

func mediaKind(drive string) string {
	p, err := windows.UTF16PtrFromString(`\\.\` + drive)
	if err != nil {
		return ""
	}
	h, err := windows.CreateFile(p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	// IOCTL_STORAGE_QUERY_PROPERTY, StorageDeviceSeekPenaltyProperty.
	// Virtual volumes can also report no seek penalty, so this is a hint.
	query := [12]byte{7}
	var reply [12]byte
	var n uint32
	if windows.DeviceIoControl(h, 0x2d1400, &query[0], 12, &reply[0], 12, &n, nil) != nil || n < 9 {
		return ""
	}
	if reply[8] != 0 {
		return "HDD-like"
	}
	return "SSD-like"
}

func defaultFolder() string {
	path := strings.Trim(os.Getenv("OLLAMA_MODELS"), " \"")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		path = filepath.Join(home, ".ollama", "models")
	}
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\`) {
		return ""
	}
	return filepath.Clean(path)
}
func modelVolume() string {
	path := defaultFolder()
	if path == "" {
		return ""
	}
	// Resolve links to another drive even before the models folder exists.
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return strings.ToUpper(filepath.VolumeName(resolved))
		}
		if !os.IsNotExist(err) || filepath.Dir(path) == path {
			return ""
		}
		path = filepath.Dir(path)
	}
}
func inspectMachine() machine {
	m := machine{Threads: runtime.NumCPU(), ModelDrive: modelVolume(), Drives: []volumeInfo{}}
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if e == nil {
		m.CPU, _, _ = k.GetStringValue("ProcessorNameString")
		m.CPU = strings.TrimSpace(m.CPU)
		k.Close()
	}
	var mem struct {
		Length, Load     uint32
		Total, Available uint64
		Other            [5]uint64
	}
	mem.Length = uint32(unsafe.Sizeof(mem))
	if ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&mem))); ok != 0 {
		m.RAM = mem.Total
		m.Available = mem.Available
	}
	m.GPUs = graphics()
	m.Drives = volumes()
	return m
}
func volumes() []volumeInfo {
	drives := []volumeInfo{}
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		drive := string(rune('A'+i)) + ":"
		root, _ := windows.UTF16PtrFromString(drive + `\`)
		typ := windows.GetDriveType(root)
		if typ != windows.DRIVE_FIXED {
			continue
		}
		var label [261]uint16
		windows.GetVolumeInformation(root, &label[0], 261, nil, nil, nil, nil, 0)
		v := volumeInfo{Drive: drive, Media: mediaKind(drive), Label: windows.UTF16ToString(label[:]), Folder: managedPath(drive), Fixed: true}
		v.Known = windows.GetDiskFreeSpaceEx(root, &v.Free, &v.Total, nil) == nil
		drives = append(drives, v)
	}
	return drives
}
