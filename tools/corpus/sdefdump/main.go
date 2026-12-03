//go:build darwin

// Command sdefdump prints an application's scripting definition, like the
// sdef tool, which needs Xcode. versions.py runs it in virtual machines,
// which lack Xcode. Build it for macOS 12 and later:
//
//	CGO_CFLAGS=-mmacosx-version-min=12.0 CGO_LDFLAGS=-mmacosx-version-min=12.0 \
//		go build -o CORPUS/sdefdump ./tools/corpus/sdefdump
package main

/*
#cgo LDFLAGS: -framework Carbon -framework CoreFoundation
#include <Carbon/Carbon.h>

static CFDataRef copySdef(const char *path) {
	CFURLRef url = CFURLCreateFromFileSystemRepresentation(NULL, (const UInt8 *)path, strlen(path), true);
	if (url == NULL) return NULL;
	CFDataRef data = NULL;
	OSAError err = OSACopyScriptingDefinitionFromURL(url, 0, &data);
	CFRelease(url);
	if (err != noErr) return NULL;
	return data;
}
*/
import "C"

import (
	"fmt"
	"os"
	"unsafe"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: sdefdump path")
		os.Exit(2)
	}
	p := C.CString(os.Args[1])
	defer C.free(unsafe.Pointer(p))
	data := C.copySdef(p)
	if data == 0 {
		fmt.Fprintln(os.Stderr, "sdefdump: no scripting definition")
		os.Exit(1)
	}
	defer C.CFRelease(C.CFTypeRef(data))
	os.Stdout.Write(C.GoBytes(unsafe.Pointer(C.CFDataGetBytePtr(data)), C.int(C.CFDataGetLength(data))))
}
