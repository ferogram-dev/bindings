package ferogram

/*
#cgo CFLAGS: -I${SRCDIR}/include
#cgo LDFLAGS: -lferogram_ffi
#include <stdlib.h>
#include <stdint.h>
#include "ferogram.h"

extern void goCallback(void *ud, int32_t status, uint8_t *data, size_t len);

static void trampoline(void *ud, int32_t status, const uint8_t *data, size_t len) {
	goCallback(ud, status, (uint8_t *)data, len);
}

static int32_t call_async(fg_client *c, const char *method, const char *args, void *ud) {
	return fg_call_async(c, method, args, trampoline, ud);
}

static int32_t connect_async(fg_client *c, void *ud) {
	return fg_connect_async(c, trampoline, ud);
}

static int32_t invoke_async(fg_client *c, const uint8_t *req, size_t n, void *ud) {
	return fg_invoke_async(c, req, n, trampoline, ud);
}
*/
import "C"

import (
	"encoding/json"
	"runtime"
	"runtime/cgo"
	"unsafe"
)

const expectedABI = 1

type cclient = *C.fg_client

type reply struct {
	status int32
	data   []byte
}

// lastError reads the error the library stored for the calling thread. The
// caller must have locked its goroutine to the OS thread for the whole
// sequence of the failing call and this read.
func lastError(rc int32) *Error {
	return &Error{
		Code:    int(rc),
		RPCCode: int(C.fg_last_rpc_code()),
		Message: C.GoString(C.fg_last_error_message()),
	}
}

func abiVersion() uint32 { return uint32(C.fg_abi_version()) }

func libVersion() string { return C.GoString(C.fg_version()) }

func nativeInit(threads uint32) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if rc := C.fg_init(C.uint32_t(threads)); rc < 0 {
		return lastError(int32(rc))
	}
	return nil
}

func nativeNew(cfg string) (cclient, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cs := C.CString(cfg)
	defer C.free(unsafe.Pointer(cs))
	var p *C.fg_client
	if rc := C.fg_client_new(cs, &p); rc < 0 {
		return nil, lastError(int32(rc))
	}
	return p, nil
}

func nativeShutdown(c cclient) { C.fg_shutdown(c) }

func nativeFree(c cclient) { C.fg_client_free(c) }

func takeBuf(b *C.fg_buf) []byte {
	if b.data == nil {
		return nil
	}
	d := C.GoBytes(unsafe.Pointer(b.data), C.int(b.len))
	C.fg_buf_free(b)
	return d
}

// startAsync allocates a one-shot reply channel, hands the library a pointer
// that finds it again in goCallback, and runs start. The pointer lives in C
// memory so no Go pointer is retained by the library.
func startAsync(start func(ud unsafe.Pointer) C.int32_t) (<-chan reply, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ch := make(chan reply, 1)
	h := cgo.NewHandle(ch)
	cell := (*C.uintptr_t)(C.malloc(C.size_t(unsafe.Sizeof(C.uintptr_t(0)))))
	*cell = C.uintptr_t(h)
	if rc := start(unsafe.Pointer(cell)); rc < 0 {
		err := lastError(int32(rc))
		C.free(unsafe.Pointer(cell))
		h.Delete()
		return nil, err
	}
	return ch, nil
}

func nativeCallAsync(c cclient, method, args string) (<-chan reply, error) {
	cm := C.CString(method)
	defer C.free(unsafe.Pointer(cm))
	ca := C.CString(args)
	defer C.free(unsafe.Pointer(ca))
	return startAsync(func(ud unsafe.Pointer) C.int32_t {
		return C.call_async(c, cm, ca, ud)
	})
}

func nativeConnectAsync(c cclient) (<-chan reply, error) {
	return startAsync(func(ud unsafe.Pointer) C.int32_t {
		return C.connect_async(c, ud)
	})
}

func nativeInvokeAsync(c cclient, req []byte) (<-chan reply, error) {
	if len(req) == 0 {
		return nil, &Error{Code: codeInvalidArg, Message: "empty request"}
	}
	return startAsync(func(ud unsafe.Pointer) C.int32_t {
		return C.invoke_async(c, (*C.uint8_t)(unsafe.Pointer(&req[0])), C.size_t(len(req)), ud)
	})
}

// nativeNextUpdate waits up to timeoutMs for one update. ok is false on a plain timeout.
func nativeNextUpdate(c cclient, timeoutMs int64) (data []byte, ok bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var out C.fg_buf
	rc := C.fg_next_update(c, C.int64_t(timeoutMs), &out)
	switch {
	case rc == C.FG_OK:
		return takeBuf(&out), true, nil
	case rc > 0:
		return nil, false, nil
	default:
		return nil, false, lastError(int32(rc))
	}
}

func nativeTLEncode(functionJSON []byte) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cs := C.CString(string(functionJSON))
	defer C.free(unsafe.Pointer(cs))
	var out C.fg_buf
	if rc := C.fg_tl_encode(cs, &out); rc < 0 {
		return nil, lastError(int32(rc))
	}
	return takeBuf(&out), nil
}

func nativeTLDecode(function string, data []byte) (json.RawMessage, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cf := C.CString(function)
	defer C.free(unsafe.Pointer(cf))
	if len(data) == 0 {
		return nil, &Error{Code: codeInvalidArg, Message: "empty data"}
	}
	var out C.fg_buf
	if rc := C.fg_tl_decode(cf, (*C.uint8_t)(unsafe.Pointer(&data[0])), C.size_t(len(data)), &out); rc < 0 {
		return nil, lastError(int32(rc))
	}
	return takeBuf(&out), nil
}
