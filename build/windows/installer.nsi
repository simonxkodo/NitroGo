; NitroGo installer for Windows (NSIS).
;
; Installs for the current user only, without administrator rights, into
; %LOCALAPPDATA%\Programs\NitroGo, with a Start menu shortcut and an entry in
; Settings > Apps. Built by the GitHub Actions workflow:
;
;   makensis -DVERSION=0.1.1 -DARCH=amd64 -DEXE=path\to\NitroGo.exe \
;            -DOUTFILE=NitroGo-0.1.1-windows-amd64-setup.exe build/windows/installer.nsi
;
; VERSION must be numeric (X.Y.Z).

Unicode true
ManifestDPIAware true

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef ARCH
  !define ARCH "amd64"
!endif
!ifndef EXE
  !error "Pass -DEXE=path to NitroGo.exe"
!endif
!ifndef OUTFILE
  !define OUTFILE "NitroGo-${VERSION}-windows-${ARCH}-setup.exe"
!endif

!define APP "NitroGo"
!define COMPANY "Kodobeat S.r.l."
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\NitroGo"
; Name of the start-at-login entry the app writes (Wails autostart).
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"
!define RUN_VALUE "nitrogo"
; Right-click "Send with NitroGo" on files (*) and folders (Directory).
!define MENU_FILES "Software\Classes\*\shell\NitroGo"
!define MENU_DIRS "Software\Classes\Directory\shell\NitroGo"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "${APP} ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey /LANG=0 "ProductName" "${APP}"
VIAddVersionKey /LANG=0 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=0 "FileDescription" "${APP} Setup"
VIAddVersionKey /LANG=0 "CompanyName" "${COMPANY}"
VIAddVersionKey /LANG=0 "LegalCopyright" "© 2026 ${COMPANY}"

!include "MUI2.nsh"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP}.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(RunNow)"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"
!insertmacro MUI_LANGUAGE "Spanish"
!insertmacro MUI_LANGUAGE "PortugueseBR"

LangString RunNow ${LANG_ENGLISH} "Open NitroGo now"
LangString RunNow ${LANG_ITALIAN} "Apri NitroGo adesso"
LangString RunNow ${LANG_SPANISH} "Abrir NitroGo ahora"
LangString RunNow ${LANG_PORTUGUESEBR} "Abrir o NitroGo agora"

LangString SendWith ${LANG_ENGLISH} "Send with NitroGo"
LangString SendWith ${LANG_ITALIAN} "Invia con NitroGo"
LangString SendWith ${LANG_SPANISH} "Enviar con NitroGo"
LangString SendWith ${LANG_PORTUGUESEBR} "Enviar com o NitroGo"

; Adds "Send with NitroGo" to the right-click menu of one kind of item.
!macro AddMenu KEY
  WriteRegStr HKCU "${KEY}" "" "$(SendWith)"
  WriteRegStr HKCU "${KEY}" "Icon" '"$INSTDIR\${APP}.exe"'
  ; Keep the entry when many items are selected (one NitroGo start per item;
  ; the running NitroGo collects them into one request).
  WriteRegStr HKCU "${KEY}" "MultiSelectModel" "Player"
  WriteRegStr HKCU "${KEY}\command" "" '"$INSTDIR\${APP}.exe" "%1"'
!macroend

; NSIS picks the language matching the Windows display language by itself.

; A running NitroGo keeps its .exe locked: close it first.
!macro CloseNitroGo
  nsExec::Exec 'taskkill /IM "${APP}.exe" /F'
  Pop $0
  Sleep 800
!macroend

Section "Install"
  !insertmacro CloseNitroGo

  SetOutPath "$INSTDIR"
  File "/oname=${APP}.exe" "${EXE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${APP}.exe"

  ; Right-click menu (Windows 11: under "Show more options") and Send To.
  !insertmacro AddMenu "${MENU_FILES}"
  !insertmacro AddMenu "${MENU_DIRS}"
  CreateShortcut "$SENDTO\${APP}.lnk" "$INSTDIR\${APP}.exe"

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "${COMPANY}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP}.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://github.com/simonxkodo/NitroGo"
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "EstimatedSize" 20000
SectionEnd

Section "Uninstall"
  !insertmacro CloseNitroGo

  Delete "$INSTDIR\${APP}.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$SENDTO\${APP}.lnk"
  DeleteRegKey HKCU "${MENU_FILES}"
  DeleteRegKey HKCU "${MENU_DIRS}"

  ; Remove start at login, written by the app itself.
  DeleteRegValue HKCU "${RUN_KEY}" "${RUN_VALUE}"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  ; Settings and received files are the user's: they are kept
  ; (%AppData%\nitrogo and Downloads\NitroShare).
SectionEnd
