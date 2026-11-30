Unicode True
!include "MUI2.nsh"

Name "Picsky"
OutFile "Picsky-0.1.0-x64-setup.exe"
InstallDir "$LOCALAPPDATA\Picsky"
RequestExecutionLevel user
SetCompressor /SOLID lzma

!define MUI_ICON "icons\icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\Picsky.exe"

!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

Section "Picsky" SEC_APP
  SetOutPath "$INSTDIR"
  File "target\release\Picsky.exe"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateShortCut "$SMPROGRAMS\Picsky.lnk" "$INSTDIR\Picsky.exe"
  CreateShortCut "$DESKTOP\Picsky.lnk" "$INSTDIR\Picsky.exe"

  WriteRegStr HKCU "Software\Picsky" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky" "DisplayName" "Picsky"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky" "DisplayVersion" "0.1.0"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky" "Publisher" "YeqingKy"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky" "NoRepair" 1
SectionEnd

Section "Uninstall"
  Delete "$INSTDIR\Picsky.exe"
  Delete "$INSTDIR\uninstall.exe"
  Delete "$SMPROGRAMS\Picsky.lnk"
  Delete "$DESKTOP\Picsky.lnk"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "Picsky"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\Picsky"
  DeleteRegKey HKCU "Software\Picsky"
  RMDir "$INSTDIR"
SectionEnd
