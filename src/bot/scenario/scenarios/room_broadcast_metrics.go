// © 2019-2026 Diarkis Inc. All rights reserved.

package scenarios

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Diarkis/diarkis-server-template/bot/scenario/lib/report"
)

type roomBroadcastErrorKind int

const (
	roomBroadcastErrConnect roomBroadcastErrorKind = iota
	roomBroadcastErrCreate
	roomBroadcastErrJoin
	roomBroadcastErrResponse
	roomBroadcastErrOffline
	roomBroadcastErrKindCount
)

var roomBroadcastErrorNames = [roomBroadcastErrKindCount]string{"connect", "create", "join", "response", "offline"}

// The unit is seconds.
var roomBroadcastLatencyBuckets = []float64{0.01, 0.025, 0.05, 0.075, 0.1, 0.125, 0.15, 0.2, 0.25, 0.3, 0.4, 0.5, 0.75, 1, 2.5, 5}

// roomBroadcastMetrics contains the client metrics of the RoomBroadcast scenario.
// The counters and the latency values are totals from the start of the process.
type roomBroadcastMetrics struct {
	sent     atomic.Uint64
	received atomic.Uint64
	// expected is the number of messages that the clients must receive. Each send adds the current number of room members.
	expected atomic.Uint64
	errors   [roomBroadcastErrKindCount]atomic.Uint64

	connected atomic.Int64
	joined    atomic.Int64
	rooms     atomic.Int64

	// latencyBuckets[i] counts the values that are more than the previous limit and not more than roomBroadcastLatencyBuckets[i]. The last element is +Inf.
	latencyBuckets []atomic.Uint64
	latencySumNano atomic.Int64
}

var roomBroadcastStats = &roomBroadcastMetrics{
	latencyBuckets: make([]atomic.Uint64, len(roomBroadcastLatencyBuckets)+1),
}

var _ report.MetricsCollector = roomBroadcastStats

func init() {
	report.RegisterCollector(roomBroadcastStats)
}

func (m *roomBroadcastMetrics) addSent(members int64) {
	m.sent.Add(1)
	m.expected.Add(uint64(members))
}

func (m *roomBroadcastMetrics) addReceived(latency time.Duration) {
	m.received.Add(1)
	sec := latency.Seconds()
	i := 0
	for i < len(roomBroadcastLatencyBuckets) && sec > roomBroadcastLatencyBuckets[i] {
		i++
	}
	m.latencyBuckets[i].Add(1)
	m.latencySumNano.Add(int64(latency))
}

func (m *roomBroadcastMetrics) addError(kind roomBroadcastErrorKind) {
	m.errors[kind].Add(1)
}

func (m *roomBroadcastMetrics) GetMetrics() string {
	var b strings.Builder
	single := func(name, kind, help string, value any) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n%s %d\n", name, help, name, kind, name, value)
	}
	single("Bot_RoomBroadcast_Sent_total", "counter", "broadcast messages sent by bot clients", m.sent.Load())
	single("Bot_RoomBroadcast_Expected_total", "counter", "broadcast messages that bot clients must receive", m.expected.Load())
	single("Bot_RoomBroadcast_Received_total", "counter", "broadcast messages received by bot clients", m.received.Load())
	single("Bot_RoomBroadcast_Connected_Clients", "gauge", "bot clients connected to a UDP server", m.connected.Load())
	single("Bot_RoomBroadcast_Joined_Clients", "gauge", "bot clients in a room", m.joined.Load())
	single("Bot_RoomBroadcast_Rooms", "gauge", "rooms created by bot clients", m.rooms.Load())

	name := "Bot_RoomBroadcast_Errors_total"
	fmt.Fprintf(&b, "# HELP %s failed operations of bot clients\n# TYPE %s counter\n", name, name)
	for i, op := range roomBroadcastErrorNames {
		fmt.Fprintf(&b, "%s{op=\"%s\"} %d\n", name, op, m.errors[i].Load())
	}

	name = "Bot_RoomBroadcast_Latency_seconds"
	fmt.Fprintf(&b, "# HELP %s one-way latency between bot clients\n# TYPE %s histogram\n", name, name)
	var cumulative uint64
	for i, upper := range roomBroadcastLatencyBuckets {
		cumulative += m.latencyBuckets[i].Load()
		fmt.Fprintf(&b, "%s_bucket{le=\"%g\"} %d\n", name, upper, cumulative)
	}
	cumulative += m.latencyBuckets[len(roomBroadcastLatencyBuckets)].Load()
	fmt.Fprintf(&b, "%s_bucket{le=\"+Inf\"} %d\n", name, cumulative)
	fmt.Fprintf(&b, "%s_sum %f\n", name, time.Duration(m.latencySumNano.Load()).Seconds())
	fmt.Fprintf(&b, "%s_count %d\n", name, cumulative)
	return b.String()
}

func (m *roomBroadcastMetrics) GetAsKV(kv *report.KeyValue) {
	received := m.received.Load()
	(*kv)["room-broadcast-sent"] = m.sent.Load()
	(*kv)["room-broadcast-expected"] = m.expected.Load()
	(*kv)["room-broadcast-received"] = received
	if received > 0 {
		(*kv)["room-broadcast-latency-average-ms"] = float64(m.latencySumNano.Load()) / float64(received) / float64(time.Millisecond)
	}
	for i, op := range roomBroadcastErrorNames {
		(*kv)["room-broadcast-error-"+op] = m.errors[i].Load()
	}
}

func (m *roomBroadcastMetrics) Print() {
	kv := report.KeyValue{}
	m.GetAsKV(&kv)
	for k, v := range kv {
		logger.Notice("%s: %v", k, v)
	}
}

func (m *roomBroadcastMetrics) Stop() {
	// There is no loop to stop.
}
