package x

import (
	"fmt"
	tm "time"
)

func f() {
	_ = tm.Now()
	tm.Sleep(1)
	_ = tm.Local
	fmt.Println("hi")
	_ = fmt.Sprintf("ok")
}
