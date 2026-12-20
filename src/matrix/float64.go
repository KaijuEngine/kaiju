//go:build F64

/******************************************************************************/
/* float64.go                                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

import "math"

type Float = float64

// FloatBits is the bit size for parsing and formatting Float values.
const FloatBits = 64

const FloatSmallestNonzero = Float(math.SmallestNonzeroFloat64)
const FloatMax = Float(math.MaxFloat64)

// FloatEpsilon is the gap between 1 and the next larger Float. The gap
// between any x and its neighbors is at most |x| * FloatEpsilon.
const FloatEpsilon = Float(0x1p-52)

func Abs[T tNumber](x T) T {
	return T(math.Abs(float64(x)))
}
