; GoGoPDF's Windows installer additions, included by MyGo through
; windows.installerInclude. The installer is per-user, so are these entries.

!macro customInstall
  ; Default apps lists the applications registered under
  ; RegisteredApplications that carry a Capabilities key naming their file
  ; associations. MyGo already writes the PDF ProgID and its OpenWithProgids
  ; entry; these make GoGoPDF visible in Default apps and in Open with.
  WriteRegStr HKCU "Software\GoGoPDF\Capabilities" "ApplicationName" "GoGoPDF"
  WriteRegStr HKCU "Software\GoGoPDF\Capabilities" "ApplicationDescription" "GoGoPDF PDF viewer"
  WriteRegStr HKCU "Software\GoGoPDF\Capabilities" "ApplicationIcon" "$INSTDIR\GoGoPDF.exe,0"
  WriteRegStr HKCU "Software\GoGoPDF\Capabilities" "FileAssociations\.pdf" "com.gogopdf.viewer.pdf"
  WriteRegStr HKCU "Software\RegisteredApplications" "GoGoPDF" "Software\GoGoPDF\Capabilities"
  WriteRegStr HKCU "Software\Classes\com.gogopdf.viewer.pdf\shell\open" "FriendlyAppName" "GoGoPDF"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
!macroend

!macro customUnInstall
  DeleteRegKey HKCU "Software\GoGoPDF"
  DeleteRegValue HKCU "Software\RegisteredApplications" "GoGoPDF"
  DeleteRegValue HKCU "Software\Classes\com.gogopdf.viewer.pdf\shell\open" "FriendlyAppName"
  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
!macroend
