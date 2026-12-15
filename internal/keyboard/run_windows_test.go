package keyboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRunScriptsAsWritten runs real scripts: quotes, semicolons and characters outside ASCII reach PowerShell and
// cmd untouched, and a failure says its exit code and what was written as errors.
func TestRunScriptsAsWritten(t *testing.T) {
	if _, err := powerShell(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "输出 'one'.txt")
	t.Setenv("FORGE_RUN_TEST", dir)
	script := `Add-Type -Namespace RunTest -Name U -MemberDefinition '[DllImport("user32.dll")]public static extern System.IntPtr GetDesktopWindow();'; ` +
		`$ok = [RunTest.U]::GetDesktopWindow() -ne [IntPtr]::Zero; Set-Content -LiteralPath (Join-Path $env:FORGE_RUN_TEST "输出 'one'.txt") -Value "desktop=$ok; ""quoted"""`
	if err := runScript(PowerShell, script); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil || strings.TrimSpace(string(data)) != `desktop=True; "quoted"` {
		t.Fatalf("%q, %v", data, err)
	}

	cmdOut := filepath.Join(dir, "cmd out.txt")
	if err := runScript(SystemShell, `echo a "b" & echo c> "%FORGE_RUN_TEST%\cmd out.txt"`); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(cmdOut); err != nil || strings.TrimSpace(string(data)) != "c" {
		t.Fatalf("cmd %q, %v", data, err)
	}

	err = runScript(PowerShell, `Write-Error "it broke"; exit 7`)
	if err == nil || !strings.Contains(err.Error(), "pwsh ended with exit code 7") || !strings.Contains(err.Error(), "it broke") {
		t.Fatalf("%v", err)
	}
	if err := runScript(SystemShell, `exit /b 4`); err == nil || err.Error() != "shell ended with exit code 4" {
		t.Fatalf("%v", err)
	}
	if err := runScript(PowerShell, `throw "boom"`); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("%v", err)
	}
}

// TestRunScriptsNeverWaitForInput holds that a script that asks for input ends rather than waiting for a keyboard it
// has none of.
func TestRunScriptsNeverWaitForInput(t *testing.T) {
	if _, err := powerShell(); err != nil {
		t.Skip(err)
	}
	for _, c := range []struct {
		script Script
		code   string
	}{{PowerShell, `Read-Host "name"`}, {SystemShell, `set /p x=name & pause`}} {
		done := make(chan error, 1)
		go func() { done <- runScript(c.script, c.code) }()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s %q is waiting for input", c.script, c.code)
		}
	}
}

// TestScriptsHaveNoWindow holds that the command line asks Windows for no console, which is what keeps a console or
// Windows Terminal from opening over the program in front.
func TestScriptsHaveNoWindow(t *testing.T) {
	for _, s := range []Script{PowerShell, SystemShell} {
		cmd, err := scriptCommand(s, "exit")
		if err != nil {
			t.Skip(err)
		}
		const createNoWindow = 0x08000000
		if a := cmd.SysProcAttr; a == nil || !a.HideWindow || a.CreationFlags&createNoWindow == 0 {
			t.Errorf("%s: %+v", s, cmd.SysProcAttr)
		}
	}
	cmd, _ := scriptCommand(SystemShell, `echo "x"`)
	if !strings.HasSuffix(cmd.SysProcAttr.CmdLine, ` /d /s /c "echo "x""`) {
		t.Errorf("%s", cmd.SysProcAttr.CmdLine)
	}
}
