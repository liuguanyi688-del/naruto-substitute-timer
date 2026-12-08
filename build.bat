@echo off
setlocal
cd /d "%~dp0"
if not exist bin mkdir bin
rem Use Go's default cache location; honor an explicit GOCACHE.
if not defined TIMER_VERSION set "TIMER_VERSION=development"
set "VERSION_FLAGS=-X narutotimer/internal/buildinfo.Version=%TIMER_VERSION%"
rem Release binaries carry no symbol table or DWARF (-s -w, about a quarter of
rem timer-app.exe) and no build-machine paths (-trimpath); panics keep file:line.
set "LDFLAGS=-s -w %VERSION_FLAGS%"
rem Recognition parity: GOAMD64=v3 would let the compiler fuse float math (FMA).
set "GOAMD64=v1"
go mod download || goto :fail
rem The diagnostics modfile replaces Fyne with a junction into the module cache,
rem so go.sum is never consulted for it: verify the cache before using it.
go mod verify || goto :fail
echo Preparing native draw diagnostics
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\fyne-diagnostics\prepare.ps1 || goto :fail
rem The executable's own icon (taskbar, desktop shortcut, Explorer) comes from a
rem .syso the Go linker picks up automatically. Fyne's SetIcon only decorates
rem the window. windres is optional: without it the build still succeeds, just
rem with the default icon.
if not exist cmd\timer-app\appicon.syso (
  where windres >nul 2>&1 && (
    echo Compiling app icon resource
    pushd assets
    windres -i appicon.rc -o ..\cmd\timer-app\appicon.syso -O coff
    popd
  ) || echo windres not found; building without the executable icon resource
)
echo [1/5] timer CLI
go build -trimpath -ldflags "%LDFLAGS%" -o bin\timer.exe ./cmd/timer || goto :fail
echo [2/5] calibration UI
go build -trimpath -ldflags "%LDFLAGS% -H windowsgui" -o bin\timer-gui.exe ./cmd/timer-gui || goto :fail
echo [3/5] timer application
go build -trimpath -modfile bin\fyne-diagnostics\diagnostics.mod -overlay bin\fyne-diagnostics\overlay.json -ldflags "%LDFLAGS% -H windowsgui" -o bin\timer-app.exe ./cmd/timer-app || goto :fail
echo [4/5] debug application
go build -trimpath -modfile bin\fyne-diagnostics\diagnostics.mod -overlay bin\fyne-diagnostics\overlay.json -ldflags "%LDFLAGS%" -o bin\timer-app-debug.exe ./cmd/timer-app || goto :fail
echo [5/5] capture and replay diagnostics
go build -trimpath -ldflags "%LDFLAGS%" -o bin\timer-lab.exe ./cmd/timer-lab || goto :fail
echo Build complete.
exit /b 0
:fail
echo Build failed. See the error above.
exit /b 1
