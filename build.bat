@echo off
setlocal
cd /d "%~dp0"
where bun >nul 2>&1 || (echo bun not found on PATH & exit /b 1)
where go >nul 2>&1 || (echo go not found on PATH & exit /b 1)
echo == frontend ==
pushd web
bun install || exit /b 1
bun run build || exit /b 1
popd
echo == backend ==
go build -o sdui.exe . || exit /b 1
echo Done: sdui.exe  (start your sd-server first, then run sdui.exe -> http://127.0.0.1:8080)
