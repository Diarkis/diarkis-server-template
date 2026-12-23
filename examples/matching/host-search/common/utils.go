// © 2019-2025 Diarkis Inc. All rights reserved.

package common

// HostParams is the payload of HostCmd.
type HostParams struct {
	ProfileID  string   `json:"profileID"`
	Level      int      `json:"level"`
	MaxMembers uint16   `json:"maxMembers"`
	Tags       []string `json:"tags"`
}

// HostResult is the response of HostCmd.
// Ret0 is the first return value (string) of matching.HostMatchmaking as is.
type HostResult struct {
	Ret0 string `json:"ret0"`
}

// ListParams is the payload of ListCmd.
// Rooms with level in [Level-Range, Level+Range] are searched.
type ListParams struct {
	ProfileID string   `json:"profileID"`
	Level     int      `json:"level"`
	Range     int      `json:"range"`
	Tags      []string `json:"tags"`
	HowMany   int      `json:"howMany"`
}

// ClaimParams is the payload of ClaimCmd.
type ClaimParams struct {
	RoomID string `json:"roomID"`
}

// ClaimResult is the response of ClaimCmd.
type ClaimResult struct {
	RoomID    string   `json:"roomID"`
	OwnerID   string   `json:"ownerID"`
	MemberIDs []string `json:"memberIDs"`
}

// UpdateParams is the payload of UpdateCmd.
type UpdateParams struct {
	Level int `json:"level"`
}

// UpdateResult is the response of UpdateCmd.
type UpdateResult struct {
	OldLevel int `json:"oldLevel"`
	NewLevel int `json:"newLevel"`
}

// DisbandParams is the payload of DisbandCmd.
type DisbandParams struct {
	ProfileID string `json:"profileID"`
}

// CommandError is the response body when a command fails.
type CommandError struct {
	Message string `json:"msg"`
}
