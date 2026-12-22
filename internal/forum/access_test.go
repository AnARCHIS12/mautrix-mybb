package forum

import "testing"

func TestVisibleForumsHidesAnythingPrivate(t *testing.T) {
	open := guestRights{view: true, threads: true}
	forum := func(id int64, list string) rawForum {
		return rawForum{Forum: Forum{ID: id}, parentList: list, active: true}
	}
	locked, inactive := forum(6, "1,6"), forum(7, "1,7")
	locked.password, inactive.active = "x", false
	all := []rawForum{forum(1, "1"), forum(2, "1,2"), forum(3, "1,3"), forum(4, "1,3,4"),
		forum(5, "1,5"), locked, inactive, forum(8, "99,8")}
	rights := map[int64]guestRights{
		3: {view: false},
		5: {view: true, threads: true, onlyOwn: true},
	}
	got := map[int64]bool{}
	for _, f := range visibleForums(all, rights, open) {
		got[f.ID] = true
	}
	for id, want := range map[int64]bool{1: true, 2: true, 3: false, 4: false, 5: false, 6: false, 7: false, 8: false} {
		if got[id] != want {
			t.Errorf("forum %d visible = %v, want %v", id, got[id], want)
		}
	}
}
