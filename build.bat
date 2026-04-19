@echo off
set PATH=C:\msys64\mingw64\bin;%PATH%
set CGO_ENABLED=1
go build -o tlogviewer.exe .
if %ERRORLEVEL% EQU 0 (
    echo Build successful: tlogviewer.exe
) else (
    echo Build failed!
)
