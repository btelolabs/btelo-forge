package capture

import (
	"sync"
	"syscall"
	"unsafe"
)

var (
	winmm                 = syscall.NewLazyDLL("winmm.dll")
	timeBeginPeriodProc   = winmm.NewProc("timeBeginPeriod")
	timeEndPeriodProc     = winmm.NewProc("timeEndPeriod")
	openProcessProc       = kernel32.NewProc("OpenProcess")
	closeHandleProc       = kernel32.NewProc("CloseHandle")
	getCurrentProcessProc = kernel32.NewProc("GetCurrentProcess")
	setPriorityClassProc  = kernel32.NewProc("SetPriorityClass")
	setProcessInfoProc    = kernel32.NewProc("SetProcessInformation")
)

type processPowerThrottlingState struct {
	Version     uint32
	ControlMask uint32
	StateMask   uint32
}

// disablePowerThrottling opts process h out of Windows 11 EcoQoS CPU throttling and background timer-resolution
// throttling so hidden capture/encoding processes keep real-time frame pacing when a 3D app is in front.
func disablePowerThrottling(h uintptr) {
	if h == 0 || setProcessInfoProc.Find() != nil {
		return
	}
	const (
		processPowerThrottling = 4
		executionSpeed         = 0x1
		ignoreTimerResolution  = 0x4
	)
	state := processPowerThrottlingState{
		Version:     1,
		ControlMask: executionSpeed | ignoreTimerResolution,
		StateMask:   0,
	}
	setProcessInfoProc.Call(h, processPowerThrottling, uintptr(unsafe.Pointer(&state)), unsafe.Sizeof(state))
}

// boostCaptureProcess raises the recording/capture ffmpeg process priority, disables Windows 11 EcoQoS and
// timer-resolution throttling on both ffmpeg and this process, and requests 1 ms timer resolution while capture runs.
func boostCaptureProcess(pid int) func() {
	if self, _, _ := getCurrentProcessProc.Call(); self != 0 {
		disablePowerThrottling(self)
	}
	timerOn := false
	if timeBeginPeriodProc.Find() == nil {
		if r, _, _ := timeBeginPeriodProc.Call(1); r == 0 {
			timerOn = true
		}
	}
	if pid > 0 {
		const (
			processSetInformation  = 0x0200
			highPriorityClass      = 0x00000080
			aboveNormalPriorityCls = 0x00008000
		)
		if h, _, _ := openProcessProc.Call(processSetInformation, 0, uintptr(pid)); h != 0 {
			if r, _, _ := setPriorityClassProc.Call(h, highPriorityClass); r == 0 {
				setPriorityClassProc.Call(h, aboveNormalPriorityCls)
			}
			disablePowerThrottling(h)
			closeHandleProc.Call(h)
		}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			if timerOn && timeEndPeriodProc.Find() == nil {
				timeEndPeriodProc.Call(1)
			}
		})
	}
}
