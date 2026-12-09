//go:build !linux

package term

import "errors"

func MakeRaw(fd uintptr) (restore func(), err error) {
	return nil, errors.New("raw terminal mode is only supported on linux")
}
