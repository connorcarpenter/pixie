package awtrix

import (
	"encoding/json"
	"fmt"
)

// Pool caps (F2). The firmware parses /api/notify into a 6144-byte pool and
// re-parses the draw array into an 8192-byte pool every frame. The caps
// keep about 20 % headroom under those under the 16-bytes-per-value
// estimate. Provisional until hardware check H5 pins them (plan 7.9).
const (
	MaxNotifyPool = 5 * 1024
	MaxDrawPool   = 7 * 1024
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
