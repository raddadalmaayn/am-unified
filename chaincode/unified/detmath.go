package main

// Deterministic floating-point helpers.
//
// On linux/amd64 the Go standard library's math.Exp is implemented in assembly
// that selects an FMA or a non-FMA instruction sequence at run time from the
// CPU's feature flags (math/exp_amd64.go: useFMA = HasAVX && HasFMA), and
// math.Pow calls Exp. Two endorsing peers running the same chaincode binary on
// different CPUs can therefore round differently in the last place, and a
// value that reaches a write set or a gate decision would then differ between
// endorsers. The functions below use only IEEE-754 addition, subtraction,
// multiplication and division, plus math.Frexp and math.Ldexp (exact
// bit manipulation), so their results depend only on the inputs.
//
// detExp and detLog are the portable algorithms from the Go standard library
// (src/math/exp.go and src/math/log.go, which derive from FreeBSD msun),
// copied here so that they are always used regardless of architecture.
// Copyright 2009 The Go Authors. All rights reserved. Use of this source code
// is governed by a BSD-style license that can be found in the Go LICENSE file.
//
// The chaincode is built with the default GOAMD64=v1, under which the Go
// compiler does not fuse a*b+c into an FMA instruction on amd64.

import "math"

// detExp returns e**x using only basic IEEE-754 operations.
func detExp(x float64) float64 {
	const (
		Ln2Hi = 6.93147180369123816490e-01
		Ln2Lo = 1.90821492927058770002e-10
		Log2e = 1.44269504088896338700e+00

		Overflow  = 7.09782712893383973096e+02
		Underflow = -7.45133219101941108420e+02
		NearZero  = 1.0 / (1 << 28) // 2**-28
	)

	switch {
	case math.IsNaN(x) || math.IsInf(x, 1):
		return x
	case math.IsInf(x, -1):
		return 0
	case x > Overflow:
		return math.Inf(1)
	case x < Underflow:
		return 0
	case -NearZero < x && x < NearZero:
		return 1 + x
	}

	var k int
	switch {
	case x < 0:
		k = int(Log2e*x - 0.5)
	case x > 0:
		k = int(Log2e*x + 0.5)
	}
	hi := x - float64(k)*Ln2Hi
	lo := float64(k) * Ln2Lo

	const (
		P1 = 1.66666666666666657415e-01
		P2 = -2.77777777770155933842e-03
		P3 = 6.61375632143793436117e-05
		P4 = -1.65339022054652515390e-06
		P5 = 4.13813679705723846039e-08
	)
	r := hi - lo
	t := r * r
	c := r - t*(P1+t*(P2+t*(P3+t*(P4+t*P5))))
	y := 1 - ((lo - (r*c)/(2-c)) - hi)
	return math.Ldexp(y, k)
}

// detLog returns the natural logarithm of x using only basic IEEE-754 operations.
func detLog(x float64) float64 {
	const (
		Ln2Hi = 6.93147180369123816490e-01
		Ln2Lo = 1.90821492927058770002e-10
		L1    = 6.666666666666735130e-01
		L2    = 3.999999999940941908e-01
		L3    = 2.857142874366239149e-01
		L4    = 2.222219843214978396e-01
		L5    = 1.818357216161805012e-01
		L6    = 1.531383769920937332e-01
		L7    = 1.479819860511658591e-01
	)

	switch {
	case math.IsNaN(x) || math.IsInf(x, 1):
		return x
	case x < 0:
		return math.NaN()
	case x == 0:
		return math.Inf(-1)
	}

	f1, ki := math.Frexp(x)
	if f1 < math.Sqrt2/2 {
		f1 *= 2
		ki--
	}
	f := f1 - 1
	k := float64(ki)

	s := f / (2 + f)
	s2 := s * s
	s4 := s2 * s2
	t1 := s2 * (L1 + s4*(L3+s4*(L5+s4*L7)))
	t2 := s4 * (L2 + s4*(L4+s4*L6))
	R := t1 + t2
	hfsq := 0.5 * f * f
	return k*Ln2Hi - ((hfsq - (s*(hfsq+R) + k*Ln2Lo)) - f)
}

// detPow returns base**e for base > 0.
func detPow(base, e float64) float64 {
	if e == 0 {
		return 1
	}
	return detExp(e * detLog(base))
}

// detLgamma returns ln Γ(x) for x >= 0.5 (Lanczos approximation, g = 7, n = 9).
// Every argument reaching it here is at least the prior parameter (2.0).
func detLgamma(x float64) float64 {
	lanczos := [9]float64{
		0.99999999999980993,
		676.5203681218851,
		-1259.1392167224028,
		771.32342877765313,
		-176.61502916214059,
		12.507343278686905,
		-0.13857109526572012,
		9.9843695780195716e-6,
		1.5056327351493116e-7,
	}
	const halfLog2Pi = 0.91893853320467274178 // 0.5*ln(2π)
	x -= 1
	a := lanczos[0]
	t := x + 7.5
	for i := 1; i < 9; i++ {
		a += lanczos[i] / (x + float64(i))
	}
	return halfLog2Pi + (x+0.5)*detLog(t) - t + detLog(a)
}

// betaContinuedFraction evaluates the continued fraction for the regularized
// incomplete beta function (modified Lentz). The loop exit depends only on the
// computed values, which are themselves deterministic, so every endorser
// performs the same number of iterations.
func betaContinuedFraction(a, b, x float64) float64 {
	const (
		maxIter = 10000
		eps     = 1e-15
		fpmin   = 1e-300
	)
	qab := a + b
	qap := a + 1
	qam := a - 1
	c := 1.0
	d := 1 - qab*x/qap
	if math.Abs(d) < fpmin {
		d = fpmin
	}
	d = 1 / d
	h := d
	for m := 1; m <= maxIter; m++ {
		fm := float64(m)
		m2 := 2 * fm
		aa := fm * (b - fm) * x / ((qam + m2) * (a + m2))
		d = 1 + aa*d
		if math.Abs(d) < fpmin {
			d = fpmin
		}
		c = 1 + aa/c
		if math.Abs(c) < fpmin {
			c = fpmin
		}
		d = 1 / d
		h *= d * c
		aa = -(a + fm) * (qab + fm) * x / ((a + m2) * (qap + m2))
		d = 1 + aa*d
		if math.Abs(d) < fpmin {
			d = fpmin
		}
		c = 1 + aa/c
		if math.Abs(c) < fpmin {
			c = fpmin
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < eps {
			break
		}
	}
	return h
}

// regIncBeta returns the regularized incomplete beta function I_x(a, b).
func regIncBeta(a, b, x float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	lnBeta := detLgamma(a) + detLgamma(b) - detLgamma(a+b)
	front := detExp(a*detLog(x) + b*detLog(1-x) - lnBeta)
	if x < (a+1)/(a+b+2) {
		return front * betaContinuedFraction(a, b, x) / a
	}
	return 1 - front*betaContinuedFraction(b, a, 1-x)/b
}

// betaQuantile returns x such that I_x(a, b) = p, by bisection with a fixed
// iteration count (64 halvings of [0, 1] exhaust double precision).
func betaQuantile(a, b, p float64) float64 {
	lo, hi := 0.0, 1.0
	for i := 0; i < 64; i++ {
		mid := 0.5 * (lo + hi)
		if regIncBeta(a, b, mid) < p {
			lo = mid
		} else {
			hi = mid
		}
	}
	return 0.5 * (lo + hi)
}

// betaCredibleInterval returns the equal-tailed credible interval of
// Beta(alpha, beta) with the given central mass (0.95 for a 95% interval).
func betaCredibleInterval(alpha, beta, mass float64) [2]float64 {
	tail := (1 - mass) / 2
	return [2]float64{
		betaQuantile(alpha, beta, tail),
		betaQuantile(alpha, beta, 1-tail),
	}
}
