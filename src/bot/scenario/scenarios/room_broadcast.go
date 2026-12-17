// © 2019-2026 Diarkis Inc. All rights reserved.

package scenarios

import (
	"encoding/binary"
	"encoding/json"
	"math/rand/v2"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	bot_client "github.com/Diarkis/diarkis-server-template/bot/scenario/lib/client"

	"github.com/Diarkis/diarkis/client/go/modules/room"
	"github.com/Diarkis/diarkis/client/go/udp"
	"github.com/Diarkis/diarkis/server"
	"github.com/Diarkis/diarkis/util"
)

const (
	// The first 8 bytes of a message contain the send time in Unix nanoseconds.
	roomBroadcastHeaderSize = 8
	roomBroadcastMaxRetry   = 3
	// An owner requests an endpoint at most this many times to find the target server.
	roomBroadcastMaxEndpointTry = 50
)

// RoomBroadcastScenarioParams contains the parameters of the RoomBroadcast scenario.
//
// The clients join the rooms in index order. Each room has a maximum of RoomMaxMembers clients. The first client of a room is the owner.
// Each client broadcasts messages from the time it joins a room until the scenario ends.
// If /scale/ adds clients, the new clients fill the last room before they create the next room.
type RoomBroadcastScenarioParams struct {
	ServerType     string `json:"serverType"`
	UID            string `json:"userID"`
	RoomMaxMembers int    `json:"roomMaxMembers"`
	// The unit is seconds.
	RoomTTL int `json:"roomTTL"`
	// The interval at which the server merges messages, in milliseconds. If the value is 0, the server does not merge them.
	BroadcastInterval int `json:"broadcastInterval"`
	// The number of messages that one client broadcasts in one second.
	MessagesPerSec float64 `json:"messagesPerSec"`
	// The size of one message in bytes.
	MessageSize int  `json:"messageSize"`
	Reliable    bool `json:"reliable"`
	// The timeout to connect, to create a room, and to join a room, in seconds.
	OpTimeout int `json:"opTimeout"`

	// Servers is the list of UDP servers in the host:port format. If it is not empty, the scenario assigns the rooms to the servers in turn.
	Servers []string `json:"servers"`
	// The room number across all bots is RoomOffset + RoomStride * (the room number in this bot).
	RoomOffset int `json:"roomOffset"`
	RoomStride int `json:"roomStride"`
}

type roomBroadcastRoom struct {
	// The owner closes ready after it sets roomID.
	ready  chan struct{}
	roomID string
	joined atomic.Int64
}

// roomBroadcastRooms contains the rooms of the current scenario run.
var roomBroadcastRooms = struct {
	sync.Mutex
	gp    *GlobalParams
	rooms map[int]*roomBroadcastRoom
}{}

func getRoomBroadcastRoom(gp *GlobalParams, index int) *roomBroadcastRoom {
	roomBroadcastRooms.Lock()
	defer roomBroadcastRooms.Unlock()
	if roomBroadcastRooms.gp != gp {
		roomBroadcastRooms.gp = gp
		roomBroadcastRooms.rooms = map[int]*roomBroadcastRoom{}
	}
	r, ok := roomBroadcastRooms.rooms[index]
	if !ok {
		r = &roomBroadcastRoom{ready: make(chan struct{})}
		roomBroadcastRooms.rooms[index] = r
	}
	return r
}

type RoomBroadcastScenario struct {
	gp     *GlobalParams
	params *RoomBroadcastScenarioParams
	index  int
	group  *roomBroadcastRoom
	client *udp.Client
	room   *room.Room

	connected chan struct{}
	created   chan string
	joined    chan bool
	stop      chan struct{}
	stopOnce  sync.Once
	offline   chan struct{}
	offOnce   sync.Once
}

var _ Scenario = &RoomBroadcastScenario{}

func NewRoomBroadcastScenario() Scenario {
	return &RoomBroadcastScenario{
		connected: make(chan struct{}, 1),
		created:   make(chan string, 1),
		joined:    make(chan bool, 1),
		stop:      make(chan struct{}),
		offline:   make(chan struct{}),
	}
}

// // // // // Interface Functions // // // // //
func (s *RoomBroadcastScenario) GetUserID() string {
	return s.params.UID
}

func (s *RoomBroadcastScenario) ParseParam(index int, params []byte) error {
	var p *RoomBroadcastScenarioParams
	err := json.Unmarshal(params, &p)
	if err != nil {
		logger.Error("Failed to unmarshal scenario params. %s", err.Error())
		return err
	}
	p.MessageSize = max(p.MessageSize, roomBroadcastHeaderSize)
	p.RoomStride = max(p.RoomStride, 1)
	s.params = p
	s.index = index
	return nil
}

func (s *RoomBroadcastScenario) Run(gp *GlobalParams) error {
	s.gp = gp
	p := s.params
	if p.RoomMaxMembers < 2 || p.MessagesPerSec <= 0 || p.OpTimeout < 1 {
		return util.NewError("Invalid params. roomMaxMembers:%d messagesPerSec:%v opTimeout:%d", p.RoomMaxMembers, p.MessagesPerSec, p.OpTimeout)
	}
	s.group = getRoomBroadcastRoom(gp, s.index/p.RoomMaxMembers)

	err := s.connect()
	if err != nil {
		roomBroadcastStats.addError(roomBroadcastErrConnect)
		return err
	}
	roomBroadcastStats.connected.Add(1)
	go s.loop()
	return nil
}

func (s *RoomBroadcastScenario) OnIdle() {
	// Do nothing.
}

func (s *RoomBroadcastScenario) OnScenarioEnd() error {
	s.stopOnce.Do(func() { close(s.stop) })
	return nil
}

// // // // // Connection // // // // //
func (s *RoomBroadcastScenario) isOwner() bool {
	return s.index%s.params.RoomMaxMembers == 0
}

func (s *RoomBroadcastScenario) opTimeout() time.Duration {
	return time.Duration(s.params.OpTimeout) * time.Second
}

// targetServer returns the server for this room. It returns an empty string if there is no target.
func (s *RoomBroadcastScenario) targetServer() string {
	p := s.params
	if !s.isOwner() || len(p.Servers) == 0 {
		return ""
	}
	roomNumber := p.RoomOffset + p.RoomStride*(s.index/p.RoomMaxMembers)
	return p.Servers[roomNumber%len(p.Servers)]
}

// getEndpoint gets an endpoint from the HTTP server. The HTTP server selects a UDP server at random.
func (s *RoomBroadcastScenario) getEndpoint() (string, *bot_client.Credentials, error) {
	target := s.targetServer()
	httpClient := bot_client.NewHTTPClient(s.gp.Host, s.GetUserID())
	errCount := 0
	for range roomBroadcastMaxEndpointTry {
		_, err := httpClient.Connect(s.params.ServerType, nil)
		if err != nil {
			errCount++
			if errCount >= roomBroadcastMaxRetry {
				return "", nil, util.StackError(util.NewError("Failed to connect to HTTP."), err)
			}
			time.Sleep(time.Second)
			continue
		}
		ep := httpClient.GetEndpoint(s.params.ServerType)
		if ep == nil || ep.Host == "" || ep.Port == 0 {
			return "", nil, util.NewError("Cannot get endpoint from HTTP response")
		}
		addr := net.JoinHostPort(ep.Host, strconv.Itoa(ep.Port))
		if target == "" || addr == target {
			return addr, httpClient.GetCredentials(s.params.ServerType), nil
		}
	}
	return "", nil, util.NewError("Target server is not found. target:%s", target)
}

func (s *RoomBroadcastScenario) connect() error {
	uid := s.GetUserID()
	addr, cred, err := s.getEndpoint()
	if err != nil {
		return err
	}

	cli := udp.New(s.gp.ReceiveByteSize, s.gp.UDPSendInterval)
	cli.SetID(uid)
	cli.SetEncryptionKeys(cred.SID, cred.Key, cred.Iv, cred.MacKey)
	cli.OnConnect(func() { notifyLatest(s.connected, struct{}{}) })
	cli.OnOffline(func() {
		s.offOnce.Do(func() {
			roomBroadcastStats.addError(roomBroadcastErrOffline)
			logger.Erroru(uid, "Client went offline")
			close(s.offline)
		})
	})
	cli.OnResponse(func(ver uint8, cmd uint16, status uint8, payload []byte) {
		if status != server.Ok {
			roomBroadcastStats.addError(roomBroadcastErrResponse)
			logger.Erroru(uid, "Error response. ver:%d cmd:%d status:%d payload:%s", ver, cmd, status, string(payload))
		}
	})

	r := new(room.Room)
	r.SetupAsUDP(cli)
	r.OnCreate(func(success bool, roomID string, _ uint) {
		if !success {
			roomID = ""
		}
		notifyLatest(s.created, roomID)
	})
	r.OnJoin(func(success bool, _ uint) { notifyLatest(s.joined, success) })
	r.OnMemberBroadcast(func(msg []byte) {
		if len(msg) < roomBroadcastHeaderSize {
			return
		}
		sentAt := int64(binary.BigEndian.Uint64(msg))
		roomBroadcastStats.addReceived(time.Duration(time.Now().UnixNano() - sentAt))
	})
	s.client = cli
	s.room = r

	cli.Connect(addr)
	select {
	case <-s.connected:
		return nil
	case <-time.After(s.opTimeout()):
		cli.Disconnect()
		return util.NewError("UDP connection timed out. endpoint:%s", addr)
	}
}

// notifyLatest sends v and does not block. It replaces an old value that no goroutine received.
func notifyLatest[T any](ch chan T, v T) {
	for {
		select {
		case ch <- v:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}

// // // // // Scenario loop // // // // //
func (s *RoomBroadcastScenario) loop() {
	defer func() {
		s.client.Disconnect()
		roomBroadcastStats.connected.Add(-1)
	}()

	if !s.enterRoom() {
		// A client that fails to create or join a room keeps its connection until the scenario ends.
		select {
		case <-s.stop:
		case <-s.offline:
		}
		return
	}
	s.group.joined.Add(1)
	roomBroadcastStats.joined.Add(1)
	defer func() {
		s.group.joined.Add(-1)
		roomBroadcastStats.joined.Add(-1)
		if s.isOwner() {
			roomBroadcastStats.rooms.Add(-1)
		}
	}()
	s.broadcastLoop()
}

func (s *RoomBroadcastScenario) enterRoom() bool {
	if s.isOwner() {
		return s.createRoom()
	}
	select {
	case <-s.group.ready:
	case <-s.stop:
		return false
	case <-s.offline:
		return false
	}
	return s.joinRoom()
}

func (s *RoomBroadcastScenario) createRoom() bool {
	p := s.params
	for range roomBroadcastMaxRetry {
		s.room.Create(uint16(p.RoomMaxMembers), false, true, uint16(p.RoomTTL), uint16(p.BroadcastInterval))
		select {
		case <-s.stop:
			return false
		case <-s.offline:
			return false
		case roomID := <-s.created:
			if roomID != "" {
				s.group.roomID = roomID
				close(s.group.ready)
				roomBroadcastStats.rooms.Add(1)
				return true
			}
		case <-time.After(s.opTimeout()):
		}
		roomBroadcastStats.addError(roomBroadcastErrCreate)
		logger.Erroru(s.GetUserID(), "Failed to create a room")
	}
	return false
}

func (s *RoomBroadcastScenario) joinRoom() bool {
	for range roomBroadcastMaxRetry {
		s.room.Join(s.group.roomID, nil)
		select {
		case <-s.stop:
			return false
		case <-s.offline:
			return false
		case ok := <-s.joined:
			if ok {
				return true
			}
		case <-time.After(s.opTimeout()):
		}
		roomBroadcastStats.addError(roomBroadcastErrJoin)
		logger.Erroru(s.GetUserID(), "Failed to join a room. roomID:%s", s.group.roomID)
	}
	return false
}

func (s *RoomBroadcastScenario) broadcastLoop() {
	interval := time.Duration(float64(time.Second) / s.params.MessagesPerSec)
	// Each client waits for a random time before its first message.
	first := time.NewTimer(rand.N(interval))
	defer first.Stop()
	select {
	case <-s.stop:
		return
	case <-s.offline:
		return
	case <-first.C:
	}

	msg := make([]byte, s.params.MessageSize)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		binary.BigEndian.PutUint64(msg, uint64(time.Now().UnixNano()))
		roomBroadcastStats.addSent(s.group.joined.Load())
		s.room.BroadcastTo(s.group.roomID, msg, s.params.Reliable)
		select {
		case <-s.stop:
			return
		case <-s.offline:
			return
		case <-ticker.C:
		}
	}
}
