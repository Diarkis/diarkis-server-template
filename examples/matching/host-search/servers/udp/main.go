// © 2019-2025 Diarkis Inc. All rights reserved.

package main

import (
	"encoding/json"
	"fmt"

	"github.com/Diarkis/diarkis-server-template/examples/matching/host-search/common"
	"github.com/Diarkis/diarkis/diarkisexec"
	"github.com/Diarkis/diarkis/log"
	"github.com/Diarkis/diarkis/matching"
	pmm "github.com/Diarkis/diarkis/proto/go/matching"
	"github.com/Diarkis/diarkis/server"
	"github.com/Diarkis/diarkis/user"
)

var logger = log.New("UDP")

// hostTTL is the TTL (seconds) of an empty room. Minimum is 15.
const hostTTL = 30

func main() {
	logConfigPath := "configs/shared/log.json"
	meshConfigPath := ""

	diarkisexec.SetupDiarkis(logConfigPath, meshConfigPath, &diarkisexec.Modules{
		MatchMaker: &diarkisexec.Options{ConfigPath: "configs/shared/matching.json"},
		// HostMatchmaking creates a room, so the Room module is enabled as well.
		// The Room module requires the Dive module (room.SetupWithDive panics without it).
		Room: &diarkisexec.Options{},
		Dive: &diarkisexec.Options{ConfigPath: "configs/shared/dive.json"},
	})
	diarkisexec.SetupDiarkisUDPServer("configs/udp/main.json")

	diarkisexec.SetServerCommandHandler(common.AppVersion, common.HostCmd, handleHost)
	diarkisexec.SetServerCommandHandler(common.AppVersion, common.ListCmd, handleList)
	diarkisexec.SetServerCommandHandler(common.AppVersion, common.ClaimCmd, handleClaim)

	diarkisexec.StartDiarkis()
}

// handleHost calls matching.HostMatchmaking.
func handleHost(ver uint8, cmd uint16, payload []byte, userData *user.User, next func(error)) {
	var params common.HostParams
	if err := json.Unmarshal(payload, &params); err != nil {
		respondError(userData, ver, cmd, fmt.Errorf("fail to parse payload. %w", err), next)
		return
	}

	ret0, err := matching.HostMatchmaking(userData, &matching.HostMatchmakingParams{
		ProfileID:  params.ProfileID,
		Tags:       params.Tags,
		MaxMembers: params.MaxMembers,
		TTL:        hostTTL,
		Props:      map[string]int{"level": params.Level},
	})
	if err != nil {
		respondError(userData, ver, cmd, fmt.Errorf("HostMatchmaking failed. %w", err), next)
		return
	}
	logger.Info("HostMatchmaking user:%s profile:%s level:%d tags:%v -> ret0:%q", userData.ID, params.ProfileID, params.Level, params.Tags, ret0)

	b, _ := json.Marshal(common.HostResult{Ret0: ret0})
	userData.ServerRespond(b, ver, cmd, server.Ok, true)
	next(nil)
}

// handleList calls matching.ListMatchmaking.
func handleList(ver uint8, cmd uint16, payload []byte, userData *user.User, next func(error)) {
	var params common.ListParams
	if err := json.Unmarshal(payload, &params); err != nil {
		respondError(userData, ver, cmd, fmt.Errorf("fail to parse payload. %w", err), next)
		return
	}

	// ListMatchmaking takes a list of values per property: build level-range ... level+range.
	levels := make([]int, 0, params.Range*2+1)
	for l := params.Level - params.Range; l <= params.Level+params.Range; l++ {
		if l >= 0 {
			levels = append(levels, l)
		}
	}

	listParams := &matching.ListMatchmakingParams{
		ProfileIDs: []string{params.ProfileID},
		Props:      map[string][]int{"level": levels},
		Tags:       params.Tags,
		HowMany:    params.HowMany,
	}

	// The result comes back in the callback, so respond and call next() inside it.
	matching.ListMatchmaking(userData, listParams, func(results []*pmm.SearchResult, err error) {
		if err != nil {
			respondError(userData, ver, cmd, fmt.Errorf("ListMatchmaking failed. %w", err), next)
			return
		}
		logger.Info("ListMatchmaking user:%s profile:%s levels:%v tags:%v -> %d result(s)", userData.ID, params.ProfileID, levels, params.Tags, len(results))

		b, err := json.Marshal(results)
		if err != nil {
			respondError(userData, ver, cmd, fmt.Errorf("fail to encode results. %w", err), next)
			return
		}
		userData.ServerRespond(b, ver, cmd, server.Ok, true)
		next(nil)
	})
}

// handleClaim calls matching.ClaimMatchmaking to join the room found by ListMatchmaking.
func handleClaim(ver uint8, cmd uint16, payload []byte, userData *user.User, next func(error)) {
	var params common.ClaimParams
	if err := json.Unmarshal(payload, &params); err != nil {
		respondError(userData, ver, cmd, fmt.Errorf("fail to parse payload. %w", err), next)
		return
	}

	claimParams := &matching.ClaimMatchmakingParams{
		RoomID: params.RoomID,
		// Broadcast to the room members when the user joins.
		Message: []byte(userData.ID + " joined"),
	}

	// The result comes back in the callback, so respond and call next() inside it.
	matching.ClaimMatchmaking(userData, claimParams, func(roomID string, ownerID string, memberIDs []string, err error) {
		if err != nil {
			respondError(userData, ver, cmd, fmt.Errorf("ClaimMatchmaking failed. %w", err), next)
			return
		}
		logger.Info("ClaimMatchmaking user:%s room:%s -> owner:%s members:%v", userData.ID, roomID, ownerID, memberIDs)

		b, _ := json.Marshal(common.ClaimResult{RoomID: roomID, OwnerID: ownerID, MemberIDs: memberIDs})
		userData.ServerRespond(b, ver, cmd, server.Ok, true)
		next(nil)
	})
}

func respondError(userData *user.User, ver uint8, cmd uint16, err error, next func(error)) {
	logger.Warn("cmd:%d user:%s error: %v", cmd, userData.ID, err)
	b, _ := json.Marshal(common.CommandError{Message: err.Error()})
	userData.ServerRespond(b, ver, cmd, server.Bad, true)
	next(err)
}
