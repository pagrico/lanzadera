//go:build windows

package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	clsidFileOpenDialog = MustGUID("{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}")
	iidIFileOpenDialog  = MustGUID("{D57C7288-D4AD-4768-BE02-9D969532D960}")
	iidIShellItem       = MustGUID("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")

	procSHCreateItemFromParsingName = Shell32.NewProc("SHCreateItemFromParsingName")
)

// PickFolder abre el selector de carpetas moderno de Windows.
// Devuelve "" si el usuario cancela.
func PickFolder(owner uintptr, title, start string) string {
	dlg, err := CoCreate(&clsidFileOpenDialog, &iidIFileOpenDialog)
	if err != nil {
		return ""
	}
	defer Release(dlg)
	var opts uint32
	ComCall(dlg, 10, uintptr(unsafe.Pointer(&opts)))                                                       // GetOptions
	ComCall(dlg, 9, uintptr(opts|0x20 /*PICKFOLDERS*/ |0x40 /*FORCEFILESYSTEM*/ |0x800 /*PATHMUSTEXIST*/)) // SetOptions
	ComCall(dlg, 17, StrP(title))                                                                          // SetTitle
	ComCall(dlg, 18, StrP("Seleccionar carpeta"))                                                          // SetOkButtonLabel
	if start != "" {
		var item uintptr
		hr, _, _ := procSHCreateItemFromParsingName.Call(StrP(start), 0, uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item)))
		if int32(hr) >= 0 && item != 0 {
			ComCall(dlg, 12, item) // SetFolder
			Release(item)
		}
	}
	if hr := ComCall(dlg, 3, owner); int32(hr) < 0 { // Show
		return ""
	}
	var item uintptr
	if hr := ComCall(dlg, 20, uintptr(unsafe.Pointer(&item))); int32(hr) < 0 || item == 0 { // GetResult
		return ""
	}
	defer Release(item)
	var p uintptr
	if hr := ComCall(item, 5, 0x80058000 /*SIGDN_FILESYSPATH*/, uintptr(unsafe.Pointer(&p))); int32(hr) < 0 || p == 0 {
		return ""
	}
	s := GoStr(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}

// ShortcutTarget devuelve el ejecutable al que apunta un .lnk.
func ShortcutTarget(lnk string) string {
	link, err := CoCreate(&clsidShellLink, &iidIShellLinkW)
	if err != nil {
		return ""
	}
	defer Release(link)
	var pf uintptr
	if hr := ComCall(link, 0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&pf))); int32(hr) < 0 {
		return ""
	}
	defer Release(pf)
	if hr := ComCall(pf, 5, StrP(lnk), 0); int32(hr) < 0 { // Load
		return ""
	}
	buf := make([]uint16, 1024)
	if hr := ComCall(link, 3, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0); int32(hr) < 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

type filterSpec struct {
	Name *uint16
	Spec *uint16
}

// PickFile abre el selector de archivos. filters alterna nombre y patrón:
// "Programas", "*.exe", "Todos", "*.*".
func PickFile(owner uintptr, title string, filters ...string) string {
	dlg, err := CoCreate(&clsidFileOpenDialog, &iidIFileOpenDialog)
	if err != nil {
		return ""
	}
	defer Release(dlg)
	var specs []filterSpec
	for i := 0; i+1 < len(filters); i += 2 {
		specs = append(specs, filterSpec{Str(filters[i]), Str(filters[i+1])})
	}
	if len(specs) > 0 {
		ComCall(dlg, 4, uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0]))) // SetFileTypes
	}
	var opts uint32
	ComCall(dlg, 10, uintptr(unsafe.Pointer(&opts)))
	ComCall(dlg, 9, uintptr(opts|0x40 /*FORCEFILESYSTEM*/ |0x1000 /*FILEMUSTEXIST*/ |0x100000 /*NODEREFERENCELINKS*/))
	ComCall(dlg, 17, StrP(title))
	if hr := ComCall(dlg, 3, owner); int32(hr) < 0 {
		return ""
	}
	var item uintptr
	if hr := ComCall(dlg, 20, uintptr(unsafe.Pointer(&item))); int32(hr) < 0 || item == 0 {
		return ""
	}
	defer Release(item)
	var p uintptr
	if hr := ComCall(item, 5, 0x80058000, uintptr(unsafe.Pointer(&p))); int32(hr) < 0 || p == 0 {
		return ""
	}
	s := GoStr(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return s
}
