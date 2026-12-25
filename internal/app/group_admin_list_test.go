package app

import "testing"

func TestGroupAdminListCommandAliases(t *testing.T) {
	for _, command := range []string{
		"لیست ادمین ها",
		"لیست مدیران",
		"فهرست مدیران",
		"فهرست ادمین ها",
		"فهرست مدیران",
	} {
		if !isGroupAdminListCommand(command) {
			t.Errorf("expected %q to be recognized", command)
		}
	}
	for _, command := range []string{"سلام", "فهرست مدیران گروه", "لیست مدیران لطفا"} {
		if isGroupAdminListCommand(command) {
			t.Errorf("did not expect %q to be recognized", command)
		}
	}
}

func TestGroupListMemberLabelPriority(t *testing.T) {
	if got := groupListMemberLabel("علی رضایی", "ali", 123); got != "علی رضایی" {
		t.Fatalf("display name priority: got %q", got)
	}
	if got := groupListMemberLabel("", "ali", 123); got != `<a href="tg://user?id=123">کاربر</a>` {
		t.Fatalf("mention priority: got %q", got)
	}
	if got := groupListMemberLabel("", "ali", 0); got != "@ali" {
		t.Fatalf("username fallback: got %q", got)
	}
	if got := groupListMemberLabel("", "", 0); got != "کاربر ناشناس" {
		t.Fatalf("unknown identity fallback: got %q", got)
	}
}

func TestBotOwnerListCommandAliases(t *testing.T) {
	for _, command := range []string{"لیست مالکین", "لیست مالک ها", "فهرست مالکین", "OwnerList"} {
		if !isBotOwnerListCommand(command) {
			t.Errorf("expected %q to be recognized", command)
		}
	}
	for _, command := range []string{"سلام", "لیست مدیران", "لیست مالکین لطفا"} {
		if isBotOwnerListCommand(command) {
			t.Errorf("did not expect %q", command)
		}
	}
}

func TestCleanBotOwnerListCommandAliases(t *testing.T) {
	for _, command := range []string{"پاکسازی لیست مالکین", "پاکسازی لیست مالک ها", "Clean OwnerList"} {
		if !isCleanBotOwnerListCommand(command) {
			t.Errorf("expected %q to be recognized", command)
		}
	}
	for _, command := range []string{"پاکسازی لیست مدیران", "Clean ModList", "سلام"} {
		if isCleanBotOwnerListCommand(command) {
			t.Errorf("did not expect %q", command)
		}
	}
}
