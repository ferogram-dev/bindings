package ferogram

/*
#include <stdlib.h>
#include <stdint.h>
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"
)

// goCallback is the fg_callback target for every async call. It runs on a
// library worker thread and only copies the data and wakes the waiting goroutine.
//
//export goCallback
func goCallback(ud unsafe.Pointer, status C.int32_t, data *C.uint8_t, n C.size_t) {
	cell := (*C.uintptr_t)(ud)
	h := cgo.Handle(*cell)
	C.free(ud)
	ch := h.Value().(chan reply)
	h.Delete()
	var b []byte
	if n > 0 {
		b = C.GoBytes(unsafe.Pointer(data), C.int(n))
	}
	ch <- reply{status: int32(status), data: b}
}
