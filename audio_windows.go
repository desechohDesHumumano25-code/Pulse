package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type guid struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

var (
	ole            = systemDLL("ole32.dll")
	mfplat         = systemDLL("mfplat.dll")
	mfread         = systemDLL("mfreadwrite.dll")
	avrt           = systemDLL("avrt.dll")
	kernel         = syscall.NewLazyDLL("kernel32.dll")
	coInit         = ole.NewProc("CoInitializeEx")
	coUninit       = ole.NewProc("CoUninitialize")
	coCreate       = ole.NewProc("CoCreateInstance")
	coFree         = ole.NewProc("CoTaskMemFree")
	mfStartup      = mfplat.NewProc("MFStartup")
	mfShutdown     = mfplat.NewProc("MFShutdown")
	mfCreateType   = mfplat.NewProc("MFCreateMediaType")
	mfInitWave     = mfplat.NewProc("MFInitMediaTypeFromWaveFormatEx")
	mfGetWave      = mfplat.NewProc("MFCreateWaveFormatExFromMFMediaType")
	mfSource       = mfread.NewProc("MFCreateSourceReaderFromURL")
	createEvent    = kernel.NewProc("CreateEventW")
	waitSingle     = kernel.NewProc("WaitForSingleObject")
	closeHandle    = kernel.NewProc("CloseHandle")
	avSet          = avrt.NewProc("AvSetMmThreadCharacteristicsW")
	avRevert       = avrt.NewProc("AvRevertMmThreadCharacteristics")
	clsEnumerator  = guid{0xbcde0395, 0xe52f, 0x467c, [8]byte{0x8e, 0x3d, 0xc4, 0x57, 0x92, 0x91, 0x69, 0x2e}}
	iidEnumerator  = guid{0xa95664d2, 0x9614, 0x4f35, [8]byte{0xa7, 0x46, 0xde, 0x8d, 0xb6, 0x36, 0x17, 0xe6}}
	iidAudioClient = guid{0x1cb9ad4c, 0xdbfa, 0x4c32, [8]byte{0xb1, 0x78, 0xc2, 0xf5, 0x68, 0xa7, 0x03, 0xb2}}
	iidRender      = guid{0xf294acfc, 0x3146, 0x4483, [8]byte{0xa7, 0xbf, 0xad, 0xdc, 0xa7, 0xc2, 0x60, 0xe2}}
)

// Resolve non-KnownDLL libraries from the actual Windows system directory.
func systemDLL(name string) *syscall.LazyDLL {
	var b [32768]uint16
	k := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	n, _, _ := k.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || n >= uintptr(len(b)) {
		return syscall.NewLazyDLL(`C:\Windows\System32\` + name)
	}
	return syscall.NewLazyDLL(filepath.Join(syscall.UTF16ToString(b[:n]), name))
}

type hresultError struct {
	where string
	code  uint32
}

func (e hresultError) Error() string { return fmt.Sprintf("%s: HRESULT 0x%08X", e.where, e.code) }

func hresult(hr uintptr, where string) error {
	if int32(hr) < 0 {
		return hresultError{where, uint32(hr)}
	}
	return nil
}

// deviceLost reports that the endpoint went away (unplugged, disabled or audio service restarted).
func deviceLost(e error) bool {
	var h hresultError
	if !errors.As(e, &h) {
		return false
	}
	return h.code == 0x88890004 || h.code == 0x88890010 || h.code == 0x88890026
}

//go:uintptrescapes
func com(obj uintptr, slot int, args ...uintptr) uintptr {
	vt := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vt + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	var a [12]uintptr
	a[0] = obj
	copy(a[1:], args)
	r, _, _ := syscall.SyscallN(fn, a[:len(args)+1]...)
	return r
}
func release(obj uintptr) {
	if obj != 0 {
		com(obj, 2)
	}
}
func initializeCOM() error { r, _, _ := coInit.Call(0, 0); return hresult(r, "CoInitializeEx") }
func utf(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func pcmFormat() [18]byte {
	var b [18]byte
	binary.LittleEndian.PutUint16(b[0:], 1)
	binary.LittleEndian.PutUint16(b[2:], 2)
	binary.LittleEndian.PutUint32(b[4:], rate)
	binary.LittleEndian.PutUint32(b[8:], bytesPerSecond)
	binary.LittleEndian.PutUint16(b[12:], frameBytes)
	binary.LittleEndian.PutUint16(b[14:], 16)
	return b
}

const audioStream = uintptr(0xfffffffd)
const allStreams = uintptr(0xfffffffe)

func decoderLoop(jobs <-chan *session) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	e := initializeCOM()
	if e == nil {
		defer coUninit.Call()
		if er := mfStartup.Find(); er != nil {
			e = er
		} else {
			r, _, _ := mfStartup.Call(0x00020070, 0)
			e = hresult(r, "MFStartup")
			if e == nil {
				defer mfShutdown.Call()
			}
		}
	}
	for s := range jobs {
		if s.canceled() {
			continue
		}
		if e != nil {
			s.fail(e)
			continue
		}
		if er := decode(s); er != nil && !s.canceled() {
			s.fail(er)
		}
	}
}
func decode(s *session) error {
	if e := mfSource.Find(); e != nil {
		return e
	}
	var reader, mt uintptr
	path := utf(s.path)
	if path == nil {
		return errors.New("ruta no válida")
	}
	r, _, _ := mfSource.Call(uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&reader)))
	if e := hresult(r, "Abrir archivo (Media Foundation)"); e != nil {
		return e
	}
	defer release(reader)
	if s.canceled() {
		return nil
	}
	if e := hresult(com(reader, 4, allStreams, 0), "Desactivar streams"); e != nil {
		return e
	}
	if e := hresult(com(reader, 4, audioStream, 1), "Seleccionar audio"); e != nil {
		return e
	}
	r, _, _ = mfCreateType.Call(uintptr(unsafe.Pointer(&mt)))
	if e := hresult(r, "Crear formato"); e != nil {
		return e
	}
	defer release(mt)
	fmtb := pcmFormat()
	r, _, _ = mfInitWave.Call(mt, uintptr(unsafe.Pointer(&fmtb[0])), 18)
	if e := hresult(r, "Configurar PCM"); e != nil {
		return e
	}
	if e := hresult(com(reader, 7, audioStream, 0, mt), "Convertir a PCM estéreo 48 kHz"); e != nil {
		return e
	}
	if e := verifyPCM(reader); e != nil {
		return e
	}
	// Source Reader calls are synchronous, but isolated from renderer and GUI.
	for !s.canceled() {
		var flags uint32
		var sample uintptr
		if e := hresult(com(reader, 9, audioStream, 0, 0, uintptr(unsafe.Pointer(&flags)), 0, uintptr(unsafe.Pointer(&sample))), "Decodificar"); e != nil {
			release(sample)
			return e
		}
		if flags&1 != 0 {
			release(sample)
			return errors.New("error del lector multimedia")
		}
		// Verify that a reported format change still matches our fixed output.
		if flags&0x20 != 0 {
			if e := verifyPCM(reader); e != nil {
				release(sample)
				return e
			}
		}
		if sample != 0 {
			e := copySample(s, sample)
			release(sample)
			if e != nil {
				return e
			}
		}
		if flags&2 != 0 {
			s.eof.Store(true)
			return nil
		}
	}
	return nil
}
func verifyPCM(reader uintptr) error {
	var actual uintptr
	if e := hresult(com(reader, 6, audioStream, uintptr(unsafe.Pointer(&actual))), "Consultar formato"); e != nil {
		return e
	}
	defer release(actual)
	var wf uintptr
	var sz uint32
	r, _, _ := mfGetWave.Call(actual, uintptr(unsafe.Pointer(&wf)), uintptr(unsafe.Pointer(&sz)), 0)
	if e := hresult(r, "Verificar formato"); e != nil {
		return e
	}
	defer coFree.Call(wf)
	if wf == 0 || sz < 16 {
		return errors.New("formato PCM incompleto")
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(wf)), int(sz))
	if binary.LittleEndian.Uint16(b[2:]) != 2 || binary.LittleEndian.Uint32(b[4:]) != rate || binary.LittleEndian.Uint16(b[12:]) != frameBytes || binary.LittleEndian.Uint16(b[14:]) != 16 {
		return errors.New("el decodificador no produjo el formato PCM solicitado")
	}
	tag := binary.LittleEndian.Uint16(b)
	if tag != 1 && !(tag == 0xfffe && sz >= 40 && binary.LittleEndian.Uint32(b[24:]) == 1) {
		return errors.New("PCM entero no disponible")
	}
	return nil
}
func copySample(s *session, sample uintptr) error {
	var buf uintptr
	if e := hresult(com(sample, 41, uintptr(unsafe.Pointer(&buf))), "Unir muestra"); e != nil {
		return e
	}
	defer release(buf)
	var data uintptr
	var size uint32
	if e := hresult(com(buf, 3, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&size))), "Bloquear muestra"); e != nil {
		return e
	}
	defer com(buf, 4)
	if size == 0 {
		return nil
	}
	if data == 0 || size%frameBytes != 0 {
		return errors.New("muestra PCM no alineada")
	}
	p := unsafe.Slice((*byte)(unsafe.Pointer(data)), int(size))
	for len(p) > 0 && !s.canceled() {
		n := s.pcm.put(p)
		p = p[n:]
		if n == 0 {
			time.Sleep(10 * time.Millisecond)
		}
	}
	return nil
}

type output struct {
	enumerator, device, client, render, event uintptr
	capacity                                  uint32
	mm                                        uintptr
}

func (o *output) close() {
	if o.client != 0 {
		com(o.client, 11)
	}
	release(o.render)
	release(o.client)
	release(o.device)
	release(o.enumerator)
	if o.event != 0 {
		closeHandle.Call(o.event)
	}
	if o.mm != 0 {
		avRevert.Call(o.mm)
	}
}
func openOutput(o *output) error {
	r, _, _ := coCreate.Call(uintptr(unsafe.Pointer(&clsEnumerator)), 0, 23, uintptr(unsafe.Pointer(&iidEnumerator)), uintptr(unsafe.Pointer(&o.enumerator)))
	if e := hresult(r, "Enumerador de audio"); e != nil {
		return e
	}
	if e := hresult(com(o.enumerator, 4, 0, 1, uintptr(unsafe.Pointer(&o.device))), "Dispositivo predeterminado"); e != nil {
		return e
	}
	if e := hresult(com(o.device, 3, uintptr(unsafe.Pointer(&iidAudioClient)), 23, 0, uintptr(unsafe.Pointer(&o.client))), "Activar WASAPI"); e != nil {
		return e
	}
	f := pcmFormat()
	if e := hresult(com(o.client, 3, 0, 0x80040000, 2000000, 0, uintptr(unsafe.Pointer(&f[0])), 0), "Inicializar WASAPI compartido"); e != nil {
		return e
	}
	if e := hresult(com(o.client, 4, uintptr(unsafe.Pointer(&o.capacity))), "Tamaño del búfer"); e != nil {
		return e
	}
	if o.capacity == 0 {
		return errors.New("búfer WASAPI vacío")
	}
	o.event, _, _ = createEvent.Call(0, 0, 0, 0)
	if o.event == 0 {
		return errors.New("no se pudo crear evento WASAPI")
	}
	if e := hresult(com(o.client, 13, o.event), "Asociar evento WASAPI"); e != nil {
		return e
	}
	return hresult(com(o.client, 14, uintptr(unsafe.Pointer(&iidRender)), uintptr(unsafe.Pointer(&o.render))), "Servicio de salida")
}
func rendererLoop(jobs <-chan *session) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	e := initializeCOM()
	if e == nil {
		defer coUninit.Call()
	}
	for s := range jobs {
		if s.canceled() {
			continue
		}
		if e != nil {
			s.fail(e)
			continue
		}
		if er := render(s); er != nil && !s.canceled() {
			s.fail(er)
		}
	}
}
func render(s *session) error { return renderWith(s, playOutput) }

// renderWith pauses when the endpoint disappears. Resuming opens the current default
// device, so unplugging headphones never sends the music to the speakers by itself.
func renderWith(s *session, play func(*session) (bool, error)) error {
	played := false
	for {
		opened, e := play(s)
		played = played || opened
		if e == nil || s.canceled() || !played || (opened && !deviceLost(e)) {
			return e
		}
		s.paused.Store(true)
		s.lost.Store(true)
		s.transition(paused)
		for s.paused.Load() {
			if s.canceled() {
				return nil
			}
			time.Sleep(20 * time.Millisecond)
		}
		s.lost.Store(false)
	}
}

// playOutput reports whether the device could be opened, plus the error that ended playback.
func playOutput(s *session) (bool, error) {
	var o output
	defer o.close()
	if e := openOutput(&o); e != nil {
		return false, e
	}
	return true, o.play(s)
}
func (o *output) play(s *session) error {
	began := s.created
	if s.canceled() {
		return nil
	}
	// Start with enough PCM for the endpoint or 100 ms, whichever is larger.
	target := max(int(o.capacity)*frameBytes, bytesPerSecond/10)
	target = min(target, len(s.pcm.data))
	for s.pcm.available() < target && !s.eof.Load() {
		if s.canceled() {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	if s.canceled() {
		return nil
	}
	if s.eof.Load() && s.pcm.available() == 0 {
		s.transition(ended)
		return nil
	}
	if e := o.fill(s, o.capacity, false); e != nil {
		return e
	}
	var idx uint32
	if avSet.Find() == nil {
		class := utf("Audio")
		o.mm, _, _ = avSet.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(&idx)))
	}
	running := !s.paused.Load()
	if running {
		if e := hresult(com(o.client, 10), "Iniciar salida"); e != nil {
			return e
		}
		s.firstMS.CompareAndSwap(0, max(1, time.Since(began).Milliseconds()))
		s.transition(playing)
	} else {
		s.transition(paused)
	}
	for !s.canceled() {
		if s.paused.Load() {
			if running {
				if e := hresult(com(o.client, 11), "Pausar"); e != nil {
					return e
				}
				running = false
				s.transition(paused)
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		if !running {
			if e := hresult(com(o.client, 10), "Reanudar"); e != nil {
				return e
			}
			running = true
			s.firstMS.CompareAndSwap(0, max(1, time.Since(began).Milliseconds()))
			s.transition(playing)
		}
		var padding uint32
		if e := hresult(com(o.client, 6, uintptr(unsafe.Pointer(&padding))), "Consultar salida"); e != nil {
			return e
		}
		if padding > o.capacity {
			return errors.New("padding WASAPI inválido")
		}
		if s.eof.Load() && s.pcm.available() == 0 && padding == 0 {
			s.transition(ended)
			return nil
		}
		if n := o.capacity - padding; n > 0 {
			if e := o.fill(s, n, true); e != nil {
				return e
			}
		}
		w, _, _ := waitSingle.Call(o.event, 20)
		if w == 0xffffffff {
			return errors.New("falló espera WASAPI")
		}
	}
	return nil
}
func (o *output) fill(s *session, n uint32, countGap bool) error {
	// Never append silence after EOS, otherwise the endpoint never drains.
	if s.eof.Load() {
		n = min(n, uint32(s.pcm.available()/frameBytes))
	}
	if n == 0 {
		return nil
	}
	var p uintptr
	if e := hresult(com(o.render, 3, uintptr(n), uintptr(unsafe.Pointer(&p))), "Obtener búfer WASAPI"); e != nil {
		return e
	}
	if p == 0 {
		com(o.render, 4, uintptr(n), 2)
		return errors.New("búfer WASAPI nulo")
	}
	dst := unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n)*frameBytes)
	k := s.pcm.get(dst)
	clear(dst[k:])
	if countGap && k < len(dst) && !s.eof.Load() {
		s.gaps.Add(1)
	}
	if e := hresult(com(o.render, 4, uintptr(n), 0), "Enviar PCM"); e != nil {
		return e
	}
	s.frames.Add(uint64(k / frameBytes))
	return nil
}
