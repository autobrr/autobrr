// Copyright (c) 2021 - 2025, Ludvig Lundgren and the autobrr contributors.
// SPDX-License-Identifier: GPL-2.0-or-later

//go:build integration

package database

import (
	"fmt"
	"testing"
	"time"

	"github.com/autobrr/autobrr/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func getMockIrcChannel() domain.IrcChannel {
	return domain.IrcChannel{
		ID:         0,
		Enabled:    true,
		Name:       "ab_announcement",
		Password:   "password123",
		Detached:   true,
		Monitoring: false,
	}
}

func getMockIrcNetwork() domain.IrcNetwork {
	connectedSince := time.Now().Add(-time.Hour) // Example time 1 hour ago
	return domain.IrcNetwork{
		ID:            0,
		Name:          "Freenode",
		Enabled:       true,
		Server:        "irc.freenode.net",
		Port:          6667,
		TLS:           true,
		TLSSkipVerify: true,
		Pass:          "serverpass",
		Nick:          "nickname",
		Auth: domain.IRCAuth{
			Mechanism: domain.IRCAuthMechanismSASLPlain,
			Account:   "useraccount",
			Password:  "userpassword",
		},
		InviteCommand: "INVITE",
		UseBouncer:    true,
		BouncerAddr:   "bouncer.freenode.net",
		BouncerReplay: true,
		Channels: []domain.IrcChannel{
			getMockIrcChannel(),
		},
		Connected:      true,
		ConnectedSince: &connectedSince,
	}
}

func TestIrcRepo_StoreNetwork(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockData := getMockIrcNetwork()

		t.Run(fmt.Sprintf("StoreNetwork_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			assert.NotNil(t, mockData)

			// Execute
			err := repo.StoreNetwork(ctx, &mockData)
			require.NoError(t, err)

			// Verify
			assert.NotZero(t, mockData.ID)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, int64(int(mockData.ID)))
		})
	}
}

func TestIrcRepo_StoreChannel(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockNetwork := getMockIrcNetwork()
		mockChannel := getMockIrcChannel()

		t.Run(fmt.Sprintf("StoreChannel_Insert_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			// Execute
			err = repo.StoreChannel(ctx, mockNetwork.ID, &mockChannel)
			require.NoError(t, err)

			// Verify
			assert.NotZero(t, mockChannel.ID)

			// No need to clean up, since the test below will delete the network
		})

		t.Run(fmt.Sprintf("StoreChannel_Update_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreChannel(ctx, mockNetwork.ID, &mockChannel)
			require.NoError(t, err)

			// Update mockChannel fields
			mockChannel.Enabled = false
			mockChannel.Name = "updated_name"

			// Execute
			err = repo.StoreChannel(ctx, mockNetwork.ID, &mockChannel)
			require.NoError(t, err)

			// Verify
			fetchedChannel, fetchErr := repo.ListChannels(mockNetwork.ID)
			require.NoError(t, fetchErr)
			assert.Equal(t, mockChannel.Enabled, fetchedChannel[0].Enabled)
			assert.Equal(t, mockChannel.Name, fetchedChannel[0].Name)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})
	}
}

func TestIrcRepo_UpdateNetwork(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockData := getMockIrcNetwork()

		t.Run(fmt.Sprintf("UpdateNetwork_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			assert.NotNil(t, mockData)
			err := repo.StoreNetwork(ctx, &mockData)
			require.NoError(t, err)
			assert.NotZero(t, mockData.ID)

			// Update mockData fields
			mockData.Enabled = true
			mockData.Name = "UpdatedNetworkName"
			mockData.BouncerReplay = false

			// Execute
			err = repo.UpdateNetwork(ctx, &mockData)
			require.NoError(t, err)

			// Verify
			updatedNetwork, fetchErr := repo.GetNetworkByID(ctx, mockData.ID)
			require.NoError(t, fetchErr)
			assert.Equal(t, mockData.Enabled, updatedNetwork.Enabled)
			assert.Equal(t, mockData.Name, updatedNetwork.Name)
			assert.False(t, updatedNetwork.BouncerReplay)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockData.ID)
		})
	}
}

func TestIrcRepo_ToggleNetworkEnabled(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockData := getMockIrcNetwork()

		t.Run(fmt.Sprintf("ToggleNetworkEnabled_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			mockData.Enabled = true
			err := repo.StoreNetwork(ctx, &mockData)
			require.NoError(t, err)

			// Execute
			err = repo.ToggleNetworkEnabled(ctx, mockData.ID, false)
			require.NoError(t, err)

			// Verify
			network, err := repo.GetNetworkByID(ctx, mockData.ID)
			require.NoError(t, err)
			assert.False(t, network.Enabled)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockData.ID)
		})
	}
}

func TestIrcRepo_GetNetworkByID(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockData := getMockIrcNetwork()

		t.Run(fmt.Sprintf("GetNetworkByID_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			assert.NotNil(t, mockData)
			err := repo.StoreNetwork(ctx, &mockData)
			require.NoError(t, err)
			assert.NotZero(t, mockData.ID)

			// Execute
			fetchedNetwork, err := repo.GetNetworkByID(ctx, mockData.ID)
			require.NoError(t, err)

			// Verify
			require.NotNil(t, fetchedNetwork)
			assert.Equal(t, mockData.ID, fetchedNetwork.ID)
			assert.Equal(t, mockData.Enabled, fetchedNetwork.Enabled)
			assert.Equal(t, mockData.Name, fetchedNetwork.Name)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockData.ID)
		})
	}
}

func TestIrcRepo_DeleteNetwork(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockData := getMockIrcNetwork()

		t.Run(fmt.Sprintf("DeleteNetwork_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			assert.NotNil(t, mockData)
			err := repo.StoreNetwork(ctx, &mockData)
			require.NoError(t, err)
			assert.NotZero(t, mockData.ID)

			// Execute
			err = repo.DeleteNetwork(ctx, mockData.ID)
			require.NoError(t, err)

			// Verify
			fetchedNetwork, fetchErr := repo.GetNetworkByID(ctx, mockData.ID)
			assert.Error(t, fetchErr)
			assert.Nil(t, fetchedNetwork)
		})
	}
}

func TestIrcRepo_FindActiveNetworks(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		mockData1 := getMockIrcNetwork()
		mockData1.Enabled = true

		mockData2 := getMockIrcNetwork()
		mockData2.Enabled = false
		// These fields are required to be unique
		mockData2.Server = "irc.example.com"
		mockData2.Port = 6664
		mockData2.Nick = "nickname2"

		t.Run(fmt.Sprintf("FindActiveNetworks_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockData1)
			require.NoError(t, err)
			err = repo.StoreNetwork(ctx, &mockData2)
			require.NoError(t, err)

			// Execute
			activeNetworks, err := repo.FindActiveNetworks(ctx)
			require.NoError(t, err)

			// Verify
			require.NotEmpty(t, activeNetworks)
			require.Len(t, activeNetworks, 1)
			assert.True(t, activeNetworks[0].Enabled)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockData1.ID)
			_ = repo.DeleteNetwork(ctx, mockData2.ID)
		})
	}
}

func TestIrcRepo_ListNetworks(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)

		// Prepare mock data
		mockData1 := getMockIrcNetwork()
		mockData1.Name = "ZNetwork"
		mockData2 := getMockIrcNetwork()
		mockData2.Name = "ANetwork"
		mockData2.Server = "irc.example.com"
		mockData2.Port = 6664
		mockData2.Nick = "nickname2"

		t.Run(fmt.Sprintf("ListNetworks_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockData1)
			require.NoError(t, err)
			err = repo.StoreNetwork(ctx, &mockData2)
			require.NoError(t, err)

			// Execute
			listedNetworks, err := repo.ListNetworks(ctx)
			require.NoError(t, err)

			// Verify
			require.NotEmpty(t, listedNetworks)
			require.Len(t, listedNetworks, 2)

			// Verify the order is alphabetical based on the name
			assert.Equal(t, "ANetwork", listedNetworks[0].Name)
			assert.Equal(t, "ZNetwork", listedNetworks[1].Name)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockData1.ID)
			_ = repo.DeleteNetwork(ctx, mockData2.ID)
		})
	}
}

func TestIrcRepo_ListChannels(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)
		mockNetwork := getMockIrcNetwork()
		mockChannel := getMockIrcChannel()

		t.Run(fmt.Sprintf("ListChannels_Succeeds [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			err = repo.StoreChannel(ctx, mockNetwork.ID, &mockChannel)
			require.NoError(t, err)

			// Execute
			listedChannels, err := repo.ListChannels(mockNetwork.ID)
			require.NoError(t, err)

			// Verify
			assert.NotEmpty(t, listedChannels)
			assert.Len(t, listedChannels, 1)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})
	}
}

func TestIrcRepo_CheckExistingNetwork(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)
		mockNetwork := getMockIrcNetwork()

		t.Run(fmt.Sprintf("CheckExistingNetwork_NoMatch [%s]", dbType), func(t *testing.T) {
			// Execute
			existingNetwork, err := repo.CheckExistingNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			// Verify
			assert.Nil(t, existingNetwork)
		})

		t.Run(fmt.Sprintf("CheckExistingNetwork_MatchFound [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			// Execute
			existingNetwork, err := repo.CheckExistingNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			// Verify
			require.NotNil(t, existingNetwork)
			assert.Equal(t, mockNetwork.Server, existingNetwork.Server)
			assert.Equal(t, mockNetwork.Port, existingNetwork.Port)
			assert.Equal(t, mockNetwork.Nick, existingNetwork.Nick)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})
	}
}

func TestIrcRepo_StoreNetworkChannels(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)
		mockNetwork := getMockIrcNetwork()
		mockChannels := []domain.IrcChannel{getMockIrcChannel()}

		t.Run(fmt.Sprintf("StoreNetworkChannels_DeleteOldChannels [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			err = repo.StoreNetworkChannels(ctx, mockNetwork.ID, mockChannels)
			require.NoError(t, err)

			// Execute
			err = repo.StoreNetworkChannels(ctx, mockNetwork.ID, []domain.IrcChannel{})
			require.NoError(t, err)

			// Verify
			existingChannels, err := repo.ListChannels(mockNetwork.ID)
			require.NoError(t, err)
			assert.Empty(t, existingChannels)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})

		t.Run(fmt.Sprintf("StoreNetworkChannels_InsertNewChannels [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			// Execute
			err = repo.StoreNetworkChannels(ctx, mockNetwork.ID, mockChannels)
			require.NoError(t, err)

			// Verify
			existingChannels, err := repo.ListChannels(mockNetwork.ID)
			require.NoError(t, err)
			assert.Len(t, existingChannels, len(mockChannels))

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})
	}
}

func TestIrcRepo_UpdateChannel(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)
		mockNetwork := getMockIrcNetwork()
		mockChannel := getMockIrcChannel()

		t.Run(fmt.Sprintf("UpdateChannel_Success [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			err = repo.StoreChannel(ctx, mockNetwork.ID, &mockChannel)
			require.NoError(t, err)

			// Update mockChannel properties
			updatedChannel := mockChannel
			updatedChannel.Enabled = false
			updatedChannel.Name = "updated_name"
			updatedChannel.Password = "updated_password"

			// Execute
			err = repo.UpdateChannel(&updatedChannel)
			require.NoError(t, err)

			// Verify
			fetchedChannels, err := repo.ListChannels(mockNetwork.ID)
			require.NoError(t, err)

			fetchedChannel := fetchedChannels[0]
			assert.Equal(t, updatedChannel.Enabled, fetchedChannel.Enabled)
			assert.Equal(t, updatedChannel.Name, fetchedChannel.Name)
			assert.Equal(t, updatedChannel.Password, fetchedChannel.Password)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})
	}
}

func TestIrcRepo_UpdateInviteCommand(t *testing.T) {
	ctx := t.Context()

	for dbType, testDb := range testDBs {
		db := testDb.db
		log := setupLoggerForTest()

		repo := NewIrcRepo(log, db)
		mockNetwork := getMockIrcNetwork()

		t.Run(fmt.Sprintf("UpdateInviteCommand_Success [%s]", dbType), func(t *testing.T) {
			// Setup
			err := repo.StoreNetwork(ctx, &mockNetwork)
			require.NoError(t, err)

			// Update invite_command
			newInviteCommand := "/new_invite_command"
			err = repo.UpdateInviteCommand(mockNetwork.ID, newInviteCommand)
			require.NoError(t, err)

			// Verify
			updatedNetwork, err := repo.ListNetworks(ctx)
			require.NoError(t, err)

			assert.Equal(t, newInviteCommand, updatedNetwork[0].InviteCommand)

			// Cleanup
			_ = repo.DeleteNetwork(ctx, mockNetwork.ID)
		})
	}
}
