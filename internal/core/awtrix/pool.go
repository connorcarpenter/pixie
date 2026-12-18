package awtrix

import (
	"encoding/json"
	"fmt"
)

// Pool caps (F2). The firmware parses /api/notify into a 6144-byte pool and
// re-parses the draw array into an 8192-byte pool every frame. Hardware
// check H5 (2026-12-17): the largest notification accepted had an estimate
// of 5923, the smallest rejected 6707; a full-frame db (4355) renders in
// full. The caps sit more than 20 % under 5923. The notify pool is always
// hit first, so the draw cap equals it.
const (
	MaxNotifyPool = 4608
	MaxDrawPool   = 4608
)

// PoolCost estimates the ArduinoJson pool bytes that the JSON encoding of
// v needs: 16 per value, 16 more per object member, plus the bytes of
// every string and member name.
func PoolCost(v any) (int, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return 0, err
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return 0, err
	}
	return cost(doc), nil
}

func cost(v any) int {
	n := 16
	switch v := v.(type) {
	case string:
		n += len(v)
	case []any:
		for _, e := range v {
			n += cost(e)
		}
	case map[string]any:
		for k, e := range v {
			n += 16 + len(k) + cost(e)
		}
	}
	return n
}

// CheckNotification returns an error when n would not fit the firmware's
// pools.
func CheckNotification(n Notification) error {
	c, err := PoolCost(n)
	if err != nil {
		return err
	}
	if c > MaxNotifyPool {
		return fmt.Errorf("notification needs ~%d bytes of clock memory, more than %d", c, MaxNotifyPool)
	}
	if n.Draw != nil {
		d, err := PoolCost(n.Draw)
		if err != nil {
			return err
		}
		if d > MaxDrawPool {
			return fmt.Errorf("draw commands need ~%d bytes of clock memory, more than %d", d, MaxDrawPool)
		}
	}
	return nil
}
