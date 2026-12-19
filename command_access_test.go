package main

import "testing"

func TestBotCommandRoleAccess(t *testing.T) {
	capabilities := []botCommandCapability{
		botCommandCapabilityModeration,
		botCommandCapabilityGroupLock,
		botCommandCapabilityAdvancedSettings,
		botCommandCapabilityRoleManagement,
		botCommandCapabilityBotOwnerManagement,
	}
	owners := []string{groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner}
	for _, role := range owners {
		for _, capability := range capabilities {
			if capability == botCommandCapabilityBotOwnerManagement && role == groupRoleBotOwner {
				if botCommandRoleAllowed(role, capability) {
					t.Errorf("bot owner must not appoint or remove another bot owner")
				}
				continue
			}
			if !botCommandRoleAllowed(role, capability) {
				t.Errorf("owner role %q must have capability %q", role, capability)
			}
		}
	}
	for _, capability := range []botCommandCapability{botCommandCapabilityModeration, botCommandCapabilityGroupLock} {
		if !botCommandRoleAllowed(groupRoleAdmin, capability) {
			t.Errorf("registered bot admin must retain explicitly supported capability %q", capability)
		}
	}
	for _, capability := range []botCommandCapability{
		botCommandCapabilityAdvancedSettings,
		botCommandCapabilityRoleManagement,
		botCommandCapabilityBotOwnerManagement,
	} {
		if botCommandRoleAllowed(groupRoleAdmin, capability) {
			t.Errorf("registered bot admin must not receive unspecified capability %q", capability)
		}
	}
	for _, role := range []string{groupRoleMember, groupRoleSpecial, ""} {
		for _, capability := range capabilities {
			if botCommandRoleAllowed(role, capability) {
				t.Errorf("ordinary role %q must not have capability %q", role, capability)
			}
		}
	}
}
