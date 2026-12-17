@echo off
chcp 65001 >nul
"%~dp0CageX.exe"
if errorlevel 1 pause
