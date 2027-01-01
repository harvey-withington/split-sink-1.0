Unicode true

####
## Split Sink's installer: for the current user only, without administrator
## rights.
##
## Built by scripts/release.ps1 through `wails build -nsis`, which writes
## wails_tools.nsh and passes ARG_WAILS_AMD64_BINARY.
##
## The app is usually running, in the tray. The installer and the uninstaller
## ask it to quit (--quit), so that git and uploads stop properly, and never
## end it by force. See app/commands.go.
####

!define REQUEST_EXECUTION_LEVEL "user"
# A test build is an app of its own, beside the everyday one. The names are those
# of app/internal/instance, and release.ps1 always sets the variable.
!if "$%SPLITSINK_CHANNEL%" == "next"
    !define APP_KEY "SplitSinkNext"
    !define INFO_PRODUCTNAME "Split Sink Next"
!else
    !define APP_KEY "SplitSink"
    !define INFO_PRODUCTNAME "Split Sink"
!endif
!define UNINST_KEY_NAME "${APP_KEY}"
!define PRODUCT_EXECUTABLE "${APP_KEY}.exe"
!define COMMAND_LINE "split-sink.exe"
!define EXTENSION "split-sink-vscode.vsix"

!include "wails_tools.nsh"
!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "Sections.nsh"

!define NEW_EXECUTABLE "${APP_KEY}.new.exe"
!define LICENCES "THIRD-PARTY-LICENSES.txt"

VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"
VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

ManifestDPIAware true

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\bin\SplitSink-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
InstallDirRegKey HKCU "${UNINST_KEY}" "InstallLocation"
ShowInstDetails show

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT_EXECUTABLE}"
!define MUI_FINISHPAGE_RUN_TEXT "Open ${INFO_PRODUCTNAME}"
!define MUI_UNCONFIRMPAGE_TEXT_TOP "This removes the app and its Explorer menu. Your projects, your files in Google Drive and the app's settings stay as they are."

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

!macro STILL_RUNNING RETRY
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Split Sink is still running. Right-click its icon in the tray, choose Quit, then try again here." /SD IDCANCEL IDRETRY ${RETRY}
!macroend

# Asks the running app to quit and waits for it. EXE is a copy of the app to ask with.
!macro QUIT_APP EXE CLEANUP
    quit_app:
    StrCpy $0 0
    ExecWait '"${EXE}" --quit' $0
    ${If} $0 <> 0
        !insertmacro STILL_RUNNING quit_app
        ${CLEANUP}
        SetErrorLevel 2
        Abort "Split Sink is still running."
    ${EndIf}
!macroend

# Deletes the app. Windows can hold on to a program for a moment after it ends.
!macro DELETE_APP CLEANUP
    delete_app:
    ${For} $1 1 20
        Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
        ${IfNot} ${FileExists} "$INSTDIR\${PRODUCT_EXECUTABLE}"
            ${ExitFor}
        ${EndIf}
        Sleep 250
    ${Next}
    ${If} ${FileExists} "$INSTDIR\${PRODUCT_EXECUTABLE}"
        !insertmacro STILL_RUNNING delete_app
        ${CLEANUP}
        SetErrorLevel 2
        Abort "Split Sink is still running."
    ${EndIf}
!macroend

Section "Split Sink" SecCore
    SectionIn RO
    SetShellVarContext current
    !insertmacro wails.webview2runtime

    # The new version goes beside the old one until that has quit, so that
    # cancelling leaves the old one working.
    SetOutPath $INSTDIR
    File "/oname=${NEW_EXECUTABLE}" "${ARG_WAILS_AMD64_BINARY}"
    !insertmacro QUIT_APP "$INSTDIR\${NEW_EXECUTABLE}" 'Delete "$INSTDIR\${NEW_EXECUTABLE}"'
    !insertmacro DELETE_APP 'Delete "$INSTDIR\${NEW_EXECUTABLE}"'
    Rename "$INSTDIR\${NEW_EXECUTABLE}" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    File "/oname=LICENSE.txt" "..\..\..\..\LICENSE"
    File "..\..\bin\${LICENCES}"
    File "..\..\bin\${EXTENSION}"
    # An AI tool may be using it. Windows lets it be renamed even then.
    Delete "$INSTDIR\${COMMAND_LINE}.old"
    Rename "$INSTDIR\${COMMAND_LINE}" "$INSTDIR\${COMMAND_LINE}.old"
    File "..\..\bin\${COMMAND_LINE}"
    Delete "$INSTDIR\${COMMAND_LINE}.old"

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    WriteUninstaller "$INSTDIR\uninstall.exe"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${INFO_PRODUCTNAME}"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${INFO_PRODUCTVERSION}"
    WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${INFO_COMPANYNAME}"
    WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
    WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
    WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
    WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
    SectionGetSize ${SecCore} $0
    WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" $0
SectionEnd

Section "Explorer menu" SecMenu
SectionEnd

Section /o "Start with Windows" SecStart
SectionEnd

Section /o "Desktop shortcut" SecDesktop
    SetShellVarContext current
    CreateShortcut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
SectionEnd

# The app puts itself in Explorer, as its menu lists the connected accounts.
Section "-Features"
    StrCpy $1 ""
    ${If} ${SectionIsSelected} ${SecMenu}
        StrCpy $1 "explorerMenu"
    ${EndIf}
    ${If} ${SectionIsSelected} ${SecStart}
        StrCpy $1 "$1,startWithWindows"
    ${EndIf}
    StrCpy $0 0
    ExecWait '"$INSTDIR\${PRODUCT_EXECUTABLE}" --features "$1"' $0
    ${If} $0 <> 0
        DetailPrint "Couldn't set the Explorer menu or Start with Windows. Both are in the app's Settings."
    ${EndIf}
SectionEnd

# An update starts from how things are set now, not from the defaults.
Function .onInit
    !insertmacro wails.checkArchitecture
    ReadRegStr $0 HKCU "${UNINST_KEY}" "InstallLocation"
    ${If} $0 != ""
        ReadRegStr $0 HKCU "Software\Classes\Directory\shell\${APP_KEY}" "MUIVerb"
        ${If} $0 == ""
            !insertmacro UnselectSection ${SecMenu}
        ${EndIf}
        ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "${APP_KEY}"
        ${If} $0 != ""
            !insertmacro SelectSection ${SecStart}
        ${EndIf}
    ${EndIf}
FunctionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
    !insertmacro MUI_DESCRIPTION_TEXT ${SecCore} "The app, with a shortcut in the Start menu."
    !insertmacro MUI_DESCRIPTION_TEXT ${SecMenu} "Right-click a folder to choose where it goes, sync it or save a version. You can change this in Settings."
    !insertmacro MUI_DESCRIPTION_TEXT ${SecStart} "Start in the tray when you sign in. You can change this in Settings."
    !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "A shortcut on your desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "uninstall"
    SetShellVarContext current
    ${If} ${FileExists} "$INSTDIR\${PRODUCT_EXECUTABLE}"
        !insertmacro QUIT_APP "$INSTDIR\${PRODUCT_EXECUTABLE}" ""
        ExecWait '"$INSTDIR\${PRODUCT_EXECUTABLE}" --features'
        !insertmacro DELETE_APP ""
    ${EndIf}

    # Only what the installer put there: the user may have chosen a folder with
    # other things in it.
    Delete /REBOOTOK "$INSTDIR\${COMMAND_LINE}"
    Delete /REBOOTOK "$INSTDIR\${COMMAND_LINE}.old"
    Delete "$INSTDIR\LICENSE.txt"
    Delete "$INSTDIR\${LICENCES}"
    Delete "$INSTDIR\${EXTENSION}"
    Delete "$INSTDIR\uninstall.exe"
    SetOutPath $TEMP # or the folder would be in use
    RMDir "$INSTDIR"
    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"
    DeleteRegKey HKCU "${UNINST_KEY}"
SectionEnd
