#include "textflag.h"

TEXT kaijuWinFloat(SB), NOSPLIT|NOFRAME, $0
	FMOVS R1, F0
	FMOVS R2, F1
	FMOVS R3, F2
	JMP (R4)
