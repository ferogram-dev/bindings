package ferogram

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

const codeInvalidArg = -1

// Error is any failure reported by the native library. Code is one of the
// FG_ERR_* values from ferogram.h. For Telegram rejections (ErrRPC) RPCCode
// holds the RPC error code, for example 420 for a flood wait.
type Error struct {
	Code    int    `json:"code"`
	RPCCode int    `json:"rpc_code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	if e.RPCCode != 0 {
		return fmt.Sprintf("ferogram: %s (code %d, rpc %d)", e.Message, e.Code, e.RPCCode)
	}
	return fmt.Sprintf("ferogram: %s (code %d)", e.Message, e.Code)
}

var floodWaitRe = regexp.MustCompile(`FLOOD_WAIT\D*(\d+)`)

// FloodWait returns the seconds Telegram asked the caller to wait, for FLOOD_WAIT errors.
func (e *Error) FloodWait() (seconds int, ok bool) {
	m := floodWaitRe.FindStringSubmatch(e.Message)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	return n, true
}

// Is makes errors.Is(err, ErrNotConnected) and friends match on the code alone.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

var (
	ErrInvalidArg    = &Error{Code: -1, Message: "invalid argument"}
	ErrPanic         = &Error{Code: -2, Message: "panic"}
	ErrRPC           = &Error{Code: -3, Message: "rpc error"}
	ErrIO            = &Error{Code: -4, Message: "io error"}
	ErrDeserialize   = &Error{Code: -5, Message: "deserialize error"}
	ErrNotConnected  = &Error{Code: -6, Message: "not connected"}
	ErrClosed        = &Error{Code: -7, Message: "closed"}
	ErrDropped       = &Error{Code: -8, Message: "dropped"}
	ErrAuth          = &Error{Code: -9, Message: "auth error"}
	ErrAlreadyInit   = &Error{Code: -10, Message: "already initialised"}
	ErrWrongThread   = &Error{Code: -11, Message: "wrong thread"}
	ErrConnect       = &Error{Code: -12, Message: "connect error"}
	ErrUnknownMethod = &Error{Code: -13, Message: "unknown method"}
	ErrPeer          = &Error{Code: -14, Message: "peer error"}
)

// asyncError decodes the JSON the library passes to a callback on failure.
func asyncError(r reply) error {
	e := &Error{Code: int(r.status)}
	if err := json.Unmarshal(r.data, e); err != nil {
		e.Message = string(r.data)
	}
	e.Code = int(r.status)
	return e
}
