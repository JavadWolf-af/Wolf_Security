package main

import "testing"

func TestRoleRankHierarchy(t *testing.T) {
	cases := []struct {
		role string
		want int
	}{
		{groupRoleMember, 1},
		{groupRoleSpecial, 2},
		{groupRoleAdmin, 3},
		{groupRoleBotOwner, 4},
		{groupRoleGroupOwner, 5},
		{groupRoleSuperOwner, 6},
	}
	for _, tc := range cases {
		if got := roleRank(tc.role); got != tc.want {
			t.Errorf("roleRank(%q) = %d, want %d", tc.role, got, tc.want)
		}
	}
}

func TestCanModerateRoleHierarchy(t *testing.T) {
	allowed := [][2]string{
		{groupRoleSuperOwner, groupRoleGroupOwner},
		{groupRoleSuperOwner, groupRoleBotOwner},
		{groupRoleGroupOwner, groupRoleBotOwner},
		{groupRoleBotOwner, groupRoleAdmin},
		{groupRoleAdmin, groupRoleSpecial},
		{groupRoleSpecial, groupRoleMember},
	}
	for _, pair := range allowed {
		if !canModerateRole(pair[0], pair[1]) {
			t.Errorf("%s should be able to moderate %s", pair[0], pair[1])
		}
	}
	denied := [][2]string{
		{groupRoleBotOwner, groupRoleGroupOwner},
		{groupRoleBotOwner, groupRoleSuperOwner},
		{groupRoleGroupOwner, groupRoleSuperOwner},
		{groupRoleAdmin, groupRoleBotOwner},
		{groupRoleSpecial, groupRoleAdmin},
		{groupRoleMember, groupRoleSpecial},
		{groupRoleSpecial, groupRoleMember},
		{groupRoleBotOwner, groupRoleBotOwner},
	}
	for _, pair := range denied {
		if canModerateRole(pair[0], pair[1]) {
			t.Errorf("%s must not be able to moderate %s", pair[0], pair[1])
		}
	}
}
