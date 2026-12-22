// © 2019-2025 Diarkis Inc. All rights reserved.

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Diarkis/diarkis-server-template/examples/matching/host-search/common"
	"github.com/Diarkis/diarkis/client/go/udp"
	"github.com/Diarkis/diarkis/log"
	"github.com/Diarkis/diarkis/server"
)

var logger = log.New("CLI")

const rcvByteSize = 8000
const udpSendInterval int64 = 200

func main() {
	log.Setup("configs/shared/log.json")
	os.Exit(run())
}

func run() int {
	var (
		flagHost       = flag.String("host", "127.0.0.1:7000", "the address of the HTTP server")
		flagUID        = flag.String("uid", "", "the unique identifier of the client like user ID")
		flagClientKey  = flag.String("clientKey", "", "the client key to authenticate with the server")
		flagMode       = flag.String("mode", "", "host: create a room with HostMatchmaking / list: search rooms with ListMatchmaking")
		flagProfile    = flag.String("profile", "LevelMatch", "The matching profile to use. [LevelMatch, LevelMatchExact]")
		flagLevel      = flag.Int("userLevel", 1, "host: the level of the room / list: the level to search around")
		flagRange      = flag.Int("range", 0, "list: search levels from userLevel-range to userLevel+range")
		flagMaxMembers = flag.Int("maxMembers", 2, "host: the max members of the room")
		flagHowMany    = flag.Int("howMany", 10, "list: max number of results")
	)
	var flagTags multiString
	flag.Var(&flagTags, "tag", "The matching tag to use. Can be set multiple times.")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	flag.Parse()

	if *flagUID == "" || (*flagMode != "host" && *flagMode != "list") || *flagLevel < 0 || *flagRange < 0 {
		flag.Usage()
		return 1
	}

	cli := &client{
		uid:        *flagUID,
		mode:       *flagMode,
		profile:    *flagProfile,
		level:      *flagLevel,
		levelRange: *flagRange,
		maxMembers: uint16(*flagMaxMembers),
		howMany:    *flagHowMany,
		tags:       flagTags,
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		cli.connect(*flagHost, *flagClientKey)
	}()

	select {
	case <-ctx.Done():
		cli.uc.Disconnect()
		time.Sleep(time.Second)
	case <-done:
		// client disconnected
	}
	return 0
}

type client struct {
	uc         *udp.Client
	uid        string
	mode       string
	profile    string
	level      int
	levelRange int
	maxMembers uint16
	howMany    int
	tags       []string
}

func (c *client) connect(host string, clientKey string) {
	udpURL := fmt.Sprintf("http://%s/endpoint/type/UDP/user/%s", host, c.uid)
	fmt.Printf("Connecting to HTTP server first: %s - clientKey = %v\n", udpURL, clientKey)
	udpDecoded := getAuthInfo(udpURL, clientKey)

	if err := c.startConnection(udpDecoded, clientKey); err != nil {
		// e.g. the HTTP server returns {} when no UDP server is available
		logger.Error("fail to connect: %v (response from HTTP server: %v)", err, udpDecoded)
	}
}

func validateAuthResponse(d map[string]any) error {
	var errList []error
	for _, k := range []string{"serverHost", "serverPort", "sid", "encryptionKey", "encryptionIV", "encryptionMacKey"} {
		_, ok := d[k]
		if !ok {
			errList = append(errList, fmt.Errorf("missing property %q", k))
		}
	}

	for _, k := range []string{"serverHost", "sid", "encryptionKey", "encryptionIV", "encryptionMacKey"} {
		_, ok := d[k].(string)
		if !ok {
			errList = append(errList, fmt.Errorf("property %q is not a string", k))
		}
	}

	{
		_, ok := d["serverPort"].(float64)
		if !ok {
			errList = append(errList, fmt.Errorf("property %q is not a number", "serverPort"))
		}
	}

	return errors.Join(errList...)
}

func (c *client) startConnection(udpData map[string]interface{}, clientKey string) error {
	if err := validateAuthResponse(udpData); err != nil {
		return err
	}
	port := udpData["serverPort"].(float64)
	udpAddr := fmt.Sprintf("%s:%d", udpData["serverHost"].(string), int(port))

	fmt.Printf("UDP address = %s\n", udpAddr)

	udpSid, err := hex.DecodeString(udpData["sid"].(string))
	if err != nil {
		panic("Failed to decode hex encoded string")
	}
	udpEncKey, err := hex.DecodeString(udpData["encryptionKey"].(string))
	if err != nil {
		panic("Failed to decode hex encoded string")
	}
	udpEncIV, err := hex.DecodeString(udpData["encryptionIV"].(string))
	if err != nil {
		panic("Failed to decode hex encoded string")
	}
	udpEncMacKey, err := hex.DecodeString(udpData["encryptionMacKey"].(string))
	if err != nil {
		panic("Failed to decode hex encoded string")
	}
	fmt.Printf("UDP sid         = %s\n", udpData["sid"].(string))
	fmt.Printf("UDP key         = %s\n", udpData["encryptionKey"].(string))
	fmt.Printf("UDP iv          = %s\n", udpData["encryptionIV"].(string))
	fmt.Printf("UDP mac         = %s\n", udpData["encryptionMacKey"].(string))
	c.connectUDP(udpAddr, udpSid, udpEncKey, udpEncIV, udpEncMacKey, clientKey)

	return nil
}

func (c *client) connectUDP(addr string, sid []byte, key []byte, iv []byte, mackey []byte, clientKey string) {
	UDPClient := udp.New(rcvByteSize, udpSendInterval)
	UDPClient.SetID(c.uid)

	c.uc = UDPClient

	c.uc.SetClientKey(clientKey)
	c.uc.SetEncryptionKeys(sid, key, iv, mackey)
	c.uc.OnResponse(c.handleOnResponseUDP)
	c.uc.OnPush(c.handleOnPushUDP)
	c.uc.OnConnect(c.handleOnConnectUDP)

	done := make(chan struct{})
	c.uc.OnDisconnect(func() {
		close(done)
	})

	c.uc.Connect(addr)
	<-done
}

func (c *client) handleOnConnectUDP() {
	logger.Info("Connected UDP")
	switch c.mode {
	case "host":
		c.sendHost()
	case "list":
		c.sendList()
	}
}

func (c *client) handleOnResponseUDP(ver uint8, cmd uint16, status uint8, payload []byte) {
	logger.Debugf("UDP onResponse", "ver", ver, "cmd", cmd, "status", status, "payload", string(payload))
	if ver != common.AppVersion {
		return
	}
	switch cmd {
	case common.HostCmd:
		c.handleHostResponse(status, payload)
	case common.ListCmd:
		c.handleListResponse(status, payload)
	}
}

func (c *client) handleOnPushUDP(ver uint8, cmd uint16, payload []byte) {
	// Print every push so that we can see what the server sends while hosting.
	logger.Info("UDP onPush ver:%d cmd:%d payload:%q", ver, cmd, payload)
}

func (c *client) sendHost() {
	params := common.HostParams{
		ProfileID:  c.profile,
		Level:      c.level,
		MaxMembers: c.maxMembers,
		Tags:       c.tags,
	}
	logger.Info("HOST profile:%s level:%d maxMembers:%d tags:%v", params.ProfileID, params.Level, params.MaxMembers, params.Tags)
	b, _ := json.Marshal(params)
	c.uc.RSend(common.AppVersion, common.HostCmd, b)
}

func (c *client) handleHostResponse(status uint8, payload []byte) {
	if status != server.Ok {
		logger.Warn("HOST failed: %s", payload)
		c.uc.Disconnect()
		return
	}
	var res common.HostResult
	_ = json.Unmarshal(payload, &res)
	logger.Info("HOST ok. ret0 = %q", res.Ret0)
	// Stay connected so that the room stays searchable. Press Ctrl+C to quit.
	logger.Info("hosting... press Ctrl+C to quit")
}

func (c *client) sendList() {
	params := common.ListParams{
		ProfileID: c.profile,
		Level:     c.level,
		Range:     c.levelRange,
		Tags:      c.tags,
		HowMany:   c.howMany,
	}
	logger.Info("LIST profile:%s level:%d range:%d tags:%v howMany:%d", params.ProfileID, params.Level, params.Range, params.Tags, params.HowMany)
	b, _ := json.Marshal(params)
	c.uc.RSend(common.AppVersion, common.ListCmd, b)
}

func (c *client) handleListResponse(status uint8, payload []byte) {
	defer func() {
		time.Sleep(time.Second)
		c.uc.Disconnect()
	}()
	if status != server.Ok {
		logger.Warn("LIST failed: %s", payload)
		return
	}
	var results []map[string]any
	if err := json.Unmarshal(payload, &results); err != nil {
		logger.Error("fail to parse list result. %v (%s)", err, payload)
		return
	}
	logger.Info("LIST ok. %d room(s) found", len(results))
	for i, r := range results {
		pretty, _ := json.MarshalIndent(r, "  ", "  ")
		fmt.Printf("  [%d] %s\n", i, pretty)
	}
}

func getAuthInfo(url string, clientKey string) map[string]interface{} {
	client := &http.Client{
		Timeout: time.Second * 10,
	}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		panic(fmt.Sprintf("Error %v", err))
	}
	req.Header.Add("ClientKey", clientKey)
	resp, err := client.Do(req)
	if err != nil {
		panic(fmt.Sprintf("Error %v", err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		panic(fmt.Sprintf("Failed to read the HTTP response: %v", err))
	}
	decoded := make(map[string]interface{})
	err = json.Unmarshal(body, &decoded)
	if err != nil {
		panic(fmt.Sprintf("Failed to decode JSON response: %v - %v", err, string(body)))
	}
	return decoded
}

type multiString []string

func (m *multiString) String() string {
	return fmt.Sprint(*m)
}

func (m *multiString) Set(value string) error {
	*m = append(*m, value)
	return nil
}
