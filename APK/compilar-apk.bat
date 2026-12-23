@echo off
chcp 65001 >nul
title Compilar Lanzadera (movil)
cd /d "%~dp0"
echo.
echo  Compilando la app del movil (puede tardar unos minutos)...
echo.
where flutter >nul 2>nul
if errorlevel 1 (
  echo  No se encuentra Flutter en este PC. Abre la carpeta con el proyecto
  echo  en el entorno donde se compilo la app y ejecuta: flutter build apk --release
  pause
  exit /b 1
)
call flutter pub get
call flutter build apk --release --target-platform android-arm,android-arm64
if errorlevel 1 (
  echo.
  echo  La compilacion ha fallado. Copia el error de arriba y pasamelo.
  pause
  exit /b 1
)
copy /y "build\app\outputs\flutter-apk\app-release.apk" "..\Lanzadera (movil).apk" >nul
rem Solo se deja el APK de la carpeta principal.
del /q "build\app\outputs\flutter-apk\app-release.apk" "build\app\outputs\apk\release\app-release.apk" 2>nul
echo.
echo  Listo: "Lanzadera (movil).apk" actualizado en la carpeta del proyecto.
echo  Pasalo al movil e instalalo encima de la version anterior.
echo.
pause
