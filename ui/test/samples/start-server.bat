@echo off
rem 启动服务，端口可以传进来
setlocal EnableDelayedExpansion

set PORT=%1
if "%PORT%"=="" set PORT=8080
set "LOG=%~dp0logs\server.log"
set /a NEXT=PORT+1

:: 先看看 Java 在不在
where java >nul 2>nul
if errorlevel 1 goto nojava

for %%f in (conf\*.yml) do (
    echo 找到配置 %%f
    copy /y "%%f" "%TEMP%\%%~nxf" >nul
)

if not exist "%~dp0logs" mkdir "%~dp0logs"
echo 端口 %PORT%，日志在 "%LOG%"
java -Xmx512m -jar "%~dp0app.jar" --port=%PORT% >> "%LOG%" 2>&1
if %ERRORLEVEL% NEQ 0 (
    echo 出错了：!ERRORLEVEL!
    call :tips
    exit /b 1
)
goto :eof

:nojava
echo 没装 Java
pause
exit /b 2

:tips
type "%LOG%"
goto :eof
