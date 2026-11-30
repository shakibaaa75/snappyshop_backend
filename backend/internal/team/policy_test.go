package team

import "testing"

func TestDelegationBoundaries(t *testing.T) {
	manager := Grant{Role: Custom, Name: "Inviter", Permissions: []string{"team.invite", "orders.view"}}
	for _, target := range []Grant{
		{Role: Owner},
		{Role: "Administrator"},
		{Role: Custom, Name: "Refunds", Permissions: []string{"orders.refund"}},
	} {
		if manager.Covers(target) {
			t.Errorf("allowed delegation of %v", target)
		}
	}
	if !(Grant{Role: "Administrator"}).Valid() || (Grant{Role: Owner}).Valid() {
		t.Fatal("only assignable roles may be accepted as input")
	}
	if (Grant{Role: Custom, Name: "Invalid", Permissions: []string{"store.transfer"}}).Valid() {
		t.Fatal("accepted an unknown permission")
	}
	store := Team{Store: "first", Members: []Member{{ID: "person", Grant: manager, Status: "active"}}}
	if _, ok := store.Access("person"); !ok {
		t.Fatal("missing membership")
	}
	store.Members[0].Status = "suspended"
	if _, ok := store.Access("person"); ok {
		t.Fatal("suspended membership granted access")
	}
	if _, ok := (Team{Store: "second"}).Access("person"); ok {
		t.Fatal("membership carried across stores")
	}
}
