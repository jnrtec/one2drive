@echo off
set "APP=%~dp0dist\One2Drive.exe"
if not exist "%APP%" (
	echo Build nao encontrado. Execute build.ps1 primeiro.
	pause
	exit /b 1
)
start "One2Drive" "%APP%"
