//go:build windows

// audioeffects-snapshot 采集网易云 AudioEffects 实例的参数快照。
//
// 先用 vtable 指针（模块基址 + 0x1007c8）在私有内存里定位实例，
// 之后只盯着这 632 字节高频读，一有变化就落一条；实例消失或重建时自动重扫。
//
//	audioeffects-snapshot.exe -out snapshots.json -hz 20
//
// 字段偏移来自 neaudioeffects.dll 的 dump 函数（RVA 0x91c0，基址 edi）。
package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	processQueryInfo = 0x0400
	processVMRead    = 0x0010
	memCommit        = 0x1000
	memPrivate       = 0x20000
	vtableRVA        = 0x1007c8
	objSize          = 0x278
	listModules32    = 0x01
	invalidHandle    = ^uintptr(0)
)

var (
	k32   = syscall.NewLazyDLL("kernel32.dll")
	psapi = syscall.NewLazyDLL("psapi.dll")

	pOpenProcess        = k32.NewProc("OpenProcess")
	pVirtualQueryEx     = k32.NewProc("VirtualQueryEx")
	pReadProcessMemory  = k32.NewProc("ReadProcessMemory")
	pCreateSnapshot     = k32.NewProc("CreateToolhelp32Snapshot")
	pProcess32First     = k32.NewProc("Process32First")
	pProcess32Next      = k32.NewProc("Process32Next")
	pEnumProcessModules = psapi.NewProc("EnumProcessModulesEx")
	pGetModuleBaseName  = psapi.NewProc("GetModuleBaseNameW")
	pCloseHandle        = k32.NewProc("CloseHandle")
)

// MEMORY_BASIC_INFORMATION 的 32 位布局（目标进程与工具都是 32 位）。
type mbi struct {
	BaseAddress       uintptr
	AllocationBase    uintptr
	AllocationProtect uint32
	RegionSize        uintptr
	State             uint32
	Protect           uint32
	Type              uint32
}

type procEntry32 struct {
	Size, CntUsage, Th32ProcessID, Th32DefaultHeapID, Th32ModuleID uint32
	CntThreads, Th32ParentPID                                      uint32
	PcPriClassBase                                                 int32
	DwFlags                                                        uint32
	SzExeFile                                                      [260]byte
}

func moduleBase(h uintptr) (uintptr, error) {
	var mods [512]uintptr
	var needed uint32
	r, _, err := pEnumProcessModules.Call(h, uintptr(unsafe.Pointer(&mods[0])),
		uintptr(len(mods)*int(unsafe.Sizeof(mods[0]))), uintptr(unsafe.Pointer(&needed)), listModules32)
	if r == 0 {
		return 0, err
	}
	n := int(needed) / int(unsafe.Sizeof(mods[0]))
	for i := 0; i < n && i < len(mods); i++ {
		var buf [260]uint16
		c, _, _ := pGetModuleBaseName.Call(h, mods[i], uintptr(unsafe.Pointer(&buf[0])), 260)
		if c == 0 {
			continue
		}
		if syscall.UTF16ToString(buf[:]) == "neaudioeffects.dll" {
			return mods[i], nil
		}
	}
	return 0, fmt.Errorf("neaudioeffects.dll 未加载")
}

func findProcess() (uintptr, error) {
	snap, _, _ := pCreateSnapshot.Call(0x00000002, 0)
	if snap == 0 || snap == invalidHandle {
		return 0, fmt.Errorf("进程快照失败")
	}
	defer pCloseHandle.Call(snap)

	var pe procEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	ok, _, _ := pProcess32First.Call(snap, uintptr(unsafe.Pointer(&pe)))
	for ok != 0 {
		n := 0
		for n < len(pe.SzExeFile) && pe.SzExeFile[n] != 0 {
			n++
		}
		if string(pe.SzExeFile[:n]) == "CloudMusic.exe" {
			h, _, _ := pOpenProcess.Call(processQueryInfo|processVMRead, 0, uintptr(pe.Th32ProcessID))
			if h != 0 {
				_, err := moduleBase(h)
				pCloseHandle.Call(h)
				if err == nil {
					return uintptr(pe.Th32ProcessID), nil
				}
			}
		}
		ok, _, _ = pProcess32Next.Call(snap, uintptr(unsafe.Pointer(&pe)))
	}
	return 0, fmt.Errorf("没找到加载 neaudioeffects.dll 的 CloudMusic.exe")
}

func read(h, addr uintptr, n int) []byte {
	buf := make([]byte, n)
	var got uintptr
	r, _, _ := pReadProcessMemory.Call(h, addr, uintptr(unsafe.Pointer(&buf[0])), uintptr(n), uintptr(unsafe.Pointer(&got)))
	if r == 0 || int(got) < n {
		return nil
	}
	return buf
}

func f32(b []byte, off int) float64 {
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[off:])))
}
func u32(b []byte, off int) float64 { return float64(binary.LittleEndian.Uint32(b[off:])) }
func u8(b []byte, off int) float64  { return float64(b[off]) }

type snapshot struct {
	At    string             `json:"at"`
	Addr  string             `json:"addr"`
	Known map[string]float64 `json:"known"`
	Hex   string             `json:"hex"`
}

// decode 按 dump 函数的字段表解码，名字与 DLL 打印的标签一致。
func decode(b []byte) map[string]float64 {
	k := map[string]float64{
		"sample_format": u32(b, 0x48),
		"buffer_frames": u32(b, 0x4c),
		"channels":      u32(b, 0x50),
		"samplerate":    u32(b, 0x54),
		"bytes_sample":  u32(b, 0x58),

		"bypass":        u8(b, 0x5c),
		"loudness_on":   u8(b, 0x5d),
		"loudness_gain": f32(b, 0x60),
		"loudness_peak": f32(b, 0x64),

		"reverb_on":         u8(b, 0x68),
		"er_on":             u8(b, 0x69),
		"er_pattern":        u32(b, 0x6c),
		"er_room_size":      f32(b, 0x70),
		"er_surround_delay": f32(b, 0x74),
		"rvb_predelay":      f32(b, 0x78),
		"rvb_decay":         f32(b, 0x7c),
		"rvb_hf_damping":    f32(b, 0x80),
		"rvb_density":       f32(b, 0x84),
		"rvb_room_shape":    f32(b, 0x88),
		"rvb_quality":       u32(b, 0x8c),
		"rvb_diffusion":     f32(b, 0x90),
		"rvb_swidth":        f32(b, 0x94),

		"tc_on":          u8(b, 0x98),
		"lvl_in_center":  f32(b, 0xd8),
		"lvl_in_lfe":     f32(b, 0xdc),
		"lvl_out_front":  f32(b, 0xe0),
		"lvl_out_rear":   f32(b, 0xe4),
		"lvl_out_center": f32(b, 0xe8),
		"lvl_out_lfe":    f32(b, 0xec),
		"lvl_dry":        f32(b, 0xf0),
		"lvl_er":         f32(b, 0xf4),
		"lvl_reverb":     f32(b, 0xf8),

		"stereo_on":         u8(b, 0xfc),
		"stereo_presence":   f32(b, 0x100),
		"stereo_stereoizer": f32(b, 0x104),
		"stereo_sshaper_on": u8(b, 0x108),
		"stereo_sshaper":    f32(b, 0x10c),
		"stereo_ambience":   f32(b, 0x100), // 占位，见下方修正

		"rotate_on":       u8(b, 0x110),
		"rotate_velocity": f32(b, 0x114),

		"geq_on": u8(b, 0x118),
		"geq0":   f32(b, 0x11c),
		"geq1":   f32(b, 0x120),
		"geq2":   f32(b, 0x124),
		"geq3":   f32(b, 0x128),
		"geq4":   f32(b, 0x12c),
		"geq5":   f32(b, 0x130),
		"geq6":   f32(b, 0x134),
		"geq7":   f32(b, 0x138),
		"geq8":   f32(b, 0x13c),
		"geq9":   f32(b, 0x140),

		"bt_on":       u8(b, 0x144),
		"bass":        f32(b, 0x148),
		"treble":      f32(b, 0x14c),
		"bass_freq":   f32(b, 0x150),
		"bass_q":      f32(b, 0x154),
		"treble_freq": f32(b, 0x158),
		"treble_q":    f32(b, 0x15c),

		"peq_on":   u8(b, 0x160),
		"peq_gain": f32(b, 0x164),

		"fir_on":      u8(b, 0x21c),
		"fir_ir_size": u32(b, 0x230),
		"hp_on":       u8(b, 0x238),
		"hp_ir_size":  u32(b, 0x24c),

		"limiter_on":    u8(b, 0x254),
		"lim_threshold": f32(b, 0x258),
		"lim_attack":    f32(b, 0x25c),
		"lim_release":   f32(b, 0x260),
		"lim_out_gain":  f32(b, 0x264),
		"lim_ratio":     f32(b, 0x26c),
		"lim_infinite":  u8(b, 0x268),
	}
	k["stereo_ambience"] = f32(b, 0x100) // 修正见 main 中的二次赋值
	return k
}

func hexOf(b []byte) string {
	var sb bytes.Buffer
	for i, v := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02x", v)
	}
	return sb.String()
}

// maskedKey 生成比较键；+0x0c 与 +0x2c~+0x33 是日志时间戳缓冲，
// 每写一条日志都会变，屏蔽掉以免刷出无意义的快照。
func maskedKey(b []byte) string {
	c := append([]byte(nil), b...)
	for i := 0x0c; i < 0x10; i++ {
		c[i] = 0
	}
	for i := 0x2c; i < 0x34; i++ {
		c[i] = 0
	}
	return hexOf(c)
}

func locate(h, vt uintptr) []uintptr {
	var found []uintptr
	pat := make([]byte, 4)
	binary.LittleEndian.PutUint32(pat, uint32(vt))
	addr := uintptr(0)
	var m mbi
	for {
		q, _, _ := pVirtualQueryEx.Call(h, addr, uintptr(unsafe.Pointer(&m)), unsafe.Sizeof(m))
		if q == 0 {
			break
		}
		if m.State == memCommit && m.Type == memPrivate && m.RegionSize > 0 && m.RegionSize < (1<<24) {
			const chunk = 1 << 16
			for off := 0; off < int(m.RegionSize); off += chunk - 4 {
				n := chunk
				if off+n > int(m.RegionSize) {
					n = int(m.RegionSize) - off
				}
				if n < objSize {
					break
				}
				data := read(h, m.BaseAddress+uintptr(off), n)
				if data == nil {
					continue
				}
				i := 0
				for {
					j := bytes.Index(data[i:], pat)
					if j < 0 {
						break
					}
					found = append(found, m.BaseAddress+uintptr(off+i+j))
					i += j + 4
				}
			}
		}
		next := m.BaseAddress + m.RegionSize
		if next <= addr || next > 0x80000000 {
			break
		}
		addr = next
	}
	return found
}

func main() {
	out := flag.String("out", "snapshots.json", "输出文件")
	hz := flag.Int("hz", 20, "采样频率")
	flag.Parse()

	pid, err := findProcess()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	h, _, _ := pOpenProcess.Call(processQueryInfo|processVMRead, 0, pid)
	if h == 0 {
		fmt.Println("OpenProcess 失败")
		os.Exit(1)
	}
	defer pCloseHandle.Call(h)
	base, _ := moduleBase(h)
	vt := base + vtableRVA
	fmt.Printf("pid=%d base=0x%08x vtable=0x%08x\n", pid, base, vt)

	var mu sync.Mutex
	var snaps []snapshot
	save := func() {
		data, _ := json.MarshalIndent(snaps, "", "  ")
		os.WriteFile(*out+".tmp", data, 0o644)
		os.Rename(*out+".tmp", *out)
	}

	var objs []uintptr
	last := map[uintptr]string{}
	tick := time.Duration(1000/(*hz)) * time.Millisecond
	lastScan := time.Now().Add(-time.Hour)

	for {
		// 没有实例、或实例已失效，就重扫一遍
		need := len(objs) == 0
		for _, o := range objs {
			if read(h, o, 4) == nil {
				need = true
			}
		}
		if need && time.Since(lastScan) > 2*time.Second {
			objs = locate(h, vt)
			lastScan = time.Now()
			fmt.Printf("[%s] 定位到 %d 个实例\n", time.Now().Format("15:04:05"), len(objs))
		}

		for _, o := range objs {
			body := read(h, o, objSize)
			if body == nil {
				continue
			}
			key := maskedKey(body)
			if last[o] == key {
				continue
			}
			last[o] = key
			hexs := hexOf(body)
			k := decode(body)
			k["stereo_ambience"] = f32(body, 0x10c) // 0x10c 是 Ambience；0x104 是 Stereoizer
			k["stereo_sshaper_on"] = u8(body, 0x108)
			s := snapshot{At: time.Now().Format("15:04:05.000"), Addr: fmt.Sprintf("0x%08x", o), Known: k, Hex: hexs}
			mu.Lock()
			snaps = append(snaps, s)
			mu.Unlock()
			save()
			fmt.Printf("[%s] 快照 #%d %s geq_on=%.0f bass=%.2f treble=%.2f rvb_on=%.0f decay=%.2f\n",
				s.At, len(snaps), s.Addr, k["geq_on"], k["bass"], k["treble"], k["reverb_on"], k["rvb_decay"])
		}
		time.Sleep(tick)
	}
}
