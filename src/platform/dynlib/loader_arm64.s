//go:build darwin || (linux && !cgo) || (freebsd && cgo)

#include "textflag.h"

TEXT kaijuDlopen(SB), NOSPLIT|NOFRAME, $0
	JMP kaiju_dlopen(SB)
TEXT kaijuDlsym(SB), NOSPLIT|NOFRAME, $0
	JMP kaiju_dlsym(SB)
TEXT kaijuDlclose(SB), NOSPLIT|NOFRAME, $0
	JMP kaiju_dlclose(SB)
