package forum

import (
	"slices"
	"strconv"
	"strings"
)

type rawForum struct {
	Forum
	parentList string
	active     bool
	password   string
}

// guestRights is one permission row for the guest group.
type guestRights struct {
	view, threads, onlyOwn bool
}

func (g guestRights) readable() bool { return g.view && g.threads && !g.onlyOwn }

// visibleForums keeps only what an anonymous visitor may read. Anything doubtful is hidden.
func visibleForums(all []rawForum, perForum map[int64]guestRights, group guestRights) []Forum {
	byID := make(map[int64]rawForum, len(all))
	for _, f := range all {
		byID[f.ID] = f
	}
	var out []Forum
	for _, f := range all {
		if readable(f, byID, perForum, group) {
			out = append(out, f.Forum)
		}
	}
	return out
}

func readable(f rawForum, byID map[int64]rawForum, perForum map[int64]guestRights, group guestRights) bool {
	chain := ancestry(f.parentList, f.ID)
	for _, id := range chain {
		ancestor, ok := byID[id]
		if !ok || !ancestor.active || ancestor.password != "" {
			return false
		}
		if !effective(ancestry(ancestor.parentList, id), perForum, group).readable() {
			return false
		}
	}
	return true
}

// effective follows MyBB: the closest forum with an explicit row wins, else the group default.
func effective(chain []int64, perForum map[int64]guestRights, group guestRights) guestRights {
	for _, id := range slices.Backward(chain) {
		if rights, ok := perForum[id]; ok {
			return rights
		}
	}
	return group
}

// ancestry parses a MyBB parentlist ("1,4,9"), root first and ending with self.
func ancestry(list string, self int64) []int64 {
	var out []int64
	for _, part := range strings.Split(list, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id != self {
			out = append(out, id)
		}
	}
	return append(out, self)
}
