package calendar

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"
)

const idsPerKind = 50

// assertULIDsInCreationOrder fails unless every id is a ULID and the ids,
// listed in the order they were made, are strictly increasing: distinct, and
// sorting them gives creation order.
func assertULIDsInCreationOrder(t *testing.T, kind string, ids []string) {
	t.Helper()
	if len(ids) == 0 {
		t.Fatalf("no %s ids", kind)
	}
	for i, id := range ids {
		if _, err := ulid.ParseStrict(id); err != nil {
			t.Fatalf("%s id %q is not a ULID: %v", kind, id, err)
		}
		if i > 0 && ids[i-1] >= id {
			t.Fatalf("%s ids out of creation order or repeated: %q then %q", kind, ids[i-1], id)
		}
	}
}

// Accounts, calendars, events and reminders made back to back get distinct
// ULIDs that sort in the order they were made.
func TestStore_RecordIDsAreULIDsInCreationOrder(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)

	var accountIDs, calendarIDs, eventIDs, reminderIDs []string
	for i := range idsPerKind {
		acct, err := e.store.CreateAccount(ctx, "alice", fmt.Sprintf("dav %d", i), "caldav", "", unreachableDAV, "alice", "pw", "", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		accountIDs = append(accountIDs, acct.ID)
	}
	for i := range idsPerKind {
		cal, err := e.store.UpsertCalendar(ctx, accountIDs[0], fmt.Sprintf("Cal %d", i), fmt.Sprintf("/dav/alice/cal-%d/", i), "#60a5fa")
		if err != nil {
			t.Fatal(err)
		}
		calendarIDs = append(calendarIDs, cal.ID)
	}
	cal, err := e.store.GetCalendar(ctx, "alice", calendarIDs[0])
	if err != nil {
		t.Fatal(err)
	}
	for i := range idsPerKind {
		ev, err := e.store.Create(ctx, cal, fmt.Sprintf("uid-%d@example.com", i), "standup", "", "", "", start, start.Add(time.Hour), false)
		if err != nil {
			t.Fatal(err)
		}
		eventIDs = append(eventIDs, ev.ID)
	}
	for i := range idsPerKind {
		rem, err := e.store.AddReminder(ctx, "alice", eventIDs[0], i+1)
		if err != nil {
			t.Fatal(err)
		}
		reminderIDs = append(reminderIDs, rem.ID)
	}

	assertULIDsInCreationOrder(t, "account", accountIDs)
	assertULIDsInCreationOrder(t, "calendar", calendarIDs)
	assertULIDsInCreationOrder(t, "event", eventIDs)
	assertULIDsInCreationOrder(t, "reminder", reminderIDs)
}

// SetReminders replaces an event's reminders with new ones whose ULIDs sort
// in the order the minutes were given.
func TestSetReminders_IDsAreULIDsInCreationOrder(t *testing.T) {
	e := newTestEnv(t)
	s := e.seedUser("alice")
	minutes := make([]int, idsPerKind)
	for i := range minutes {
		minutes[i] = i + 1
	}
	rems, err := e.store.SetReminders(context.Background(), "alice", s.event.ID, minutes)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(rems))
	for i, r := range rems {
		ids[i] = r.ID
	}
	if len(ids) != idsPerKind {
		t.Fatalf("got %d reminders, want %d", len(ids), idsPerKind)
	}
	assertULIDsInCreationOrder(t, "reminder", ids)
}

// Events made through the app's JSON path get ULID record IDs and
// <ULID>@localitas iCalendar UIDs, both unique and in creation order.
func TestCreateEventJSON_IDsAndUIDsAreULIDsInCreationOrder(t *testing.T) {
	e := newTestEnv(t)
	backend := NewCalDAVBackend(e.store)
	ctx := context.Background()
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)

	var ids, uids []string
	for range idsPerKind {
		ev, err := backend.CreateEventJSON(ctx, "alice", "", "errand", "", "", "", start, start.Add(time.Hour), false)
		if err != nil {
			t.Fatal(err)
		}
		uid, ok := strings.CutSuffix(ev.RemoteUID, "@localitas")
		if !ok {
			t.Fatalf("UID %q does not end with @localitas", ev.RemoteUID)
		}
		ids = append(ids, ev.ID)
		uids = append(uids, uid)
	}
	assertULIDsInCreationOrder(t, "event", ids)
	assertULIDsInCreationOrder(t, "event UID", uids)
}

// UIDs made in a tight loop are all <ULID>@localitas and never repeat.
func TestNewEventUID_ManyAreUniqueULIDsAtLocalitas(t *testing.T) {
	const n = 10000
	seen := make(map[string]bool, n)
	ulids := make([]string, 0, n)
	for range n {
		uid := newEventUID()
		if seen[uid] {
			t.Fatalf("UID %q made twice", uid)
		}
		seen[uid] = true
		id, ok := strings.CutSuffix(uid, "@localitas")
		if !ok {
			t.Fatalf("UID %q does not end with @localitas", uid)
		}
		ulids = append(ulids, id)
	}
	assertULIDsInCreationOrder(t, "event UID", ulids)
}
