@echo off
setlocal

for %%I in ("%~dp0..") do set "ROOT=%%~fI"

if not exist "%ROOT%\src\backend\api\go.mod" (
    echo Backend API was not found under "%ROOT%\src\backend\api".
    pause
    exit /b 1
)

if not exist "%ROOT%\src\frontend\package.json" (
    echo Frontend was not found under "%ROOT%\src\frontend".
    pause
    exit /b 1
)

if not exist "%ROOT%\src\frontend\projects\customer-portal\src\main.ts" (
    echo Customer portal was not found under "%ROOT%\src\frontend\projects\customer-portal".
    exit /b 1
)

if not exist "%ROOT%\src\frontend\projects\operations-portal\src\main.ts" (
    echo Operations portal was not found under "%ROOT%\src\frontend\projects\operations-portal".
    exit /b 1
)

if not exist "%ROOT%\.env" if exist "%ROOT%\.env.example" (
    copy "%ROOT%\.env.example" "%ROOT%\.env" > nul
    echo Created .env from .env.example.
)

echo Starting Tenantly API, customer portal, and operations portal...
echo Customer portal:   http://localhost:4200
echo Operations portal: http://localhost:4300
echo PostgreSQL must already be running for the API to connect.

rem Windows Terminal supports multiple tabs. If it is unavailable, retain the
rem separate-window behavior so this script also works with classic consoles.
where wt.exe >nul 2>&1
if errorlevel 1 goto separate_windows

echo Opening services in Windows Terminal tabs...
wt.exe -w new new-tab --title "Tenantly API" -d "%ROOT%\src\backend\api" cmd /k "go run ./cmd/server" ; new-tab --title "Tenantly Frontend" -d "%ROOT%\src\frontend" cmd /k "npm start" ; new-tab --title "Tenantly Operations Portal" -d "%ROOT%\src\frontend" cmd /k "npm run start:operations"
if errorlevel 1 (
    echo Windows Terminal could not be started. Check its installation or app execution alias.
    echo The services may have started already; check before launching this script again.
    exit /b 1
)
exit /b 0

:separate_windows
echo Windows Terminal is unavailable; opening separate windows instead.
start "Tenantly API" /D "%ROOT%\src\backend\api" cmd /k "go run ./cmd/server"
start "Tenantly Frontend" /D "%ROOT%\src\frontend" cmd /k "npm start"
start "Tenantly Operations Portal" /D "%ROOT%\src\frontend" cmd /k "npm run start:operations"
