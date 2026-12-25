package app

import "testing"

func TestParseGroupMandatoryMembershipCommand(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		action   string
		argument string
		matched  bool
	}{
		{name: "Persian enable", input: "عضویت اجباری فعال", action: "enable", matched: true},
		{name: "Persian disable", input: "عضویت اجباری غیرفعال", action: "disable", matched: true},
		{name: "Persian set destination", input: "تنظیم مقصد عضویت اجباری https://t.me/example", action: "set_destination", argument: "https://t.me/example", matched: true},
		{name: "Persian change destination", input: "تغییر مقصد عضویت اجباری @example", action: "change_destination", argument: "@example", matched: true},
		{name: "Persian delete destination", input: "حذف مقصد عضویت اجباری", action: "delete_destination", matched: true},
		{name: "Persian status", input: "وضعیت عضویت اجباری", action: "status", matched: true},
		{name: "Persian delete seconds", input: "زمان حذف عضویت اجباری ۴۵", action: "set_delete_time", argument: "45", matched: true},
		{name: "English enable", input: "ForceJoin on", action: "enable", matched: true},
		{name: "English disable", input: "ForceJoin off", action: "disable", matched: true},
		{name: "English set destination", input: "SetForceJoin https://t.me/example", action: "set_destination", argument: "https://t.me/example", matched: true},
		{name: "English change destination", input: "ChangeForceJoin @example", action: "change_destination", argument: "@example", matched: true},
		{name: "English delete destination", input: "DelForceJoin", action: "delete_destination", matched: true},
		{name: "English status", input: "ForceJoinStatus", action: "status", matched: true},
		{name: "English delete seconds", input: "ForceJoinTime 45", action: "set_delete_time", argument: "45", matched: true},
		{name: "Incomplete destination", input: "تنظیم مقصد عضویت اجباری", action: "invalid", matched: true},
		{name: "Incomplete English toggle", input: "ForceJoin", action: "invalid", matched: true},
		{name: "Unrelated text", input: "سلام دوستان", matched: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			action, argument, matched := parseGroupMandatoryMembershipCommand(test.input)
			if action != test.action || argument != test.argument || matched != test.matched {
				t.Fatalf("parseGroupMandatoryMembershipCommand(%q) = (%q, %q, %t), want (%q, %q, %t)",
					test.input, action, argument, matched, test.action, test.argument, test.matched)
			}
		})
	}
}

func TestCanManageGroupMandatoryMembership(t *testing.T) {
	tests := []struct {
		role string
		want bool
	}{
		{role: groupRoleGroupOwner, want: true},
		{role: groupRoleBotOwner, want: true},
		{role: groupRoleSuperOwner, want: true},
		{role: groupRoleAdmin, want: false},
		{role: groupRoleSpecial, want: false},
		{role: groupRoleMember, want: false},
	}
	for _, test := range tests {
		t.Run(test.role, func(t *testing.T) {
			if got := canManageGroupMandatoryMembership(test.role); got != test.want {
				t.Fatalf("canManageGroupMandatoryMembership(%q) = %t, want %t", test.role, got, test.want)
			}
		})
	}
}
