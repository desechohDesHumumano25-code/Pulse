@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>nul || (echo Go 1.23 o posterior requerido.& exit /b 1)
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o PULSE.exe . || exit /b 1
go test -c -o PULSE_tests.exe . || exit /b 1
echo Compilacion finalizada.
