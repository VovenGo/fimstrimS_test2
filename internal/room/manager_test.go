package room

import "testing"

func TestHostTransfer(t *testing.T) {
	m := NewManager(0)
	r, host, err := m.CreateRoom("host", "pass")
	if err != nil {
		t.Fatal(err)
	}
	_, m2, err := m.JoinRoom(r.Code, "u2", "pass")
	if err != nil {
		t.Fatal(err)
	}
	_, m3, err := m.JoinRoom(r.Code, "u3", "pass")
	if err != nil {
		t.Fatal(err)
	}
	updated, wasHost, empty, err := m.LeaveNow(r.Code, host.GuestID)
	if err != nil {
		t.Fatal(err)
	}
	if !wasHost || empty {
		t.Fatalf("expected host leave non-empty")
	}
	if updated.HostGuestID != m2.GuestID {
		t.Fatalf("expected new host to be m2, got %s vs %s", updated.HostGuestID, m2.GuestID)
	}
	_, _, _, _ = m.LeaveNow(r.Code, m2.GuestID)
	updated, _, _, _ = m.LeaveNow(r.Code, m3.GuestID)
	if updated.ClosedAt == nil {
		t.Fatalf("expected room closed")
	}
}
