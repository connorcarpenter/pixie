package y

import . "time"

type s struct{ Now int }

func f(v s) {
	_ = Now()
	_ = v.Now
}

func (v s) Sleep(n int) s { return s{Now: n} }
