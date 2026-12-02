//go:build !windows

package capture

func boostCaptureProcess(int) func() { return func() {} }
