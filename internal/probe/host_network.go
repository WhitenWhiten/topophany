package probe

import (
	"time"

	"github.com/WhitenWhiten/topophany/internal/model"
)

const maxHostInterfaces = 4096

type hostInterfaceCounters struct{ rx, tx uint64 }

type hostNetworkSample struct {
	at         time.Time
	interfaces map[string]hostInterfaceCounters
	partial    bool // use interfaces present in both samples on Linux
}

// Use per-interface deltas so a reset cannot be masked by activity on another
// interface. Linux can retain rates for surviving interfaces when another
// interface appears, disappears or resets.
func hostNetworkRates(previous, current hostNetworkSample) model.NetworkReport {
	interval := current.at.Sub(previous.at).Seconds()
	partial := previous.partial && current.partial
	if previous.at.IsZero() || interval <= 0 || len(previous.interfaces) == 0 || !partial && len(previous.interfaces) != len(current.interfaces) {
		return model.NetworkReport{}
	}
	var rx, tx float64
	kept := 0
	for id, next := range current.interfaces {
		prev, ok := previous.interfaces[id]
		if !ok || next.rx < prev.rx || next.tx < prev.tx {
			if partial {
				continue
			}
			return model.NetworkReport{}
		}
		kept++
		rx += float64(next.rx - prev.rx)
		tx += float64(next.tx - prev.tx)
	}
	if kept == 0 {
		return model.NetworkReport{}
	}
	rx /= interval
	tx /= interval
	return model.NetworkReport{RXBytesPerSecond: &rx, TXBytesPerSecond: &tx}
}
