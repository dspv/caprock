; The last page of the Windows installer shows one link under the checkboxes.
; Tauri includes this file before it inserts the finish page (MUI_PAGE_FINISH),
; so the two defines below are read there. Nothing else in the installer is
; changed: no page, no checkbox, no install mode.
!define MUI_FINISHPAGE_LINK "Running agents across a team? Free server for up to 5 developers"
!define MUI_FINISHPAGE_LINK_LOCATION "https://caprock.dev/teams/?ref=win-setup"
