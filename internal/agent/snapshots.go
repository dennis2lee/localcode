package agent

import (
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// How long snapshots are kept.
//
// The browser and remote desktop tools save every capture they take
// (saveSnapshot), and nothing else ever removed one: a conversation's
// working directory collected them for as long as localcode was used.
// So they are kept for snapshot_max_age_days (30 unless set) and then
// removed, by a sweep over the snapshot directory of every conversation
// the daemon has, when it starts and once a day after. As with the turn
// log's bound (trace_max_age_days), the age cannot be turned off: a
// directory that grows for good is what the bound is for. A conversation
// shown after its snapshots went says so where each one was.

// DefaultSnapshotMaxAgeDays is how long a snapshot is kept when the
// config names no other age.
const DefaultSnapshotMaxAgeDays = 30

// snapshotFileName is a capture's file name (snapshotName), with the
// time it was taken.
var snapshotFileName = regexp.MustCompile(`^([0-9]{8}-[0-9]{6})-[0-9]{3,}\.png$`)

// maxSnapshotAgeDays bounds the setting: about 2,700 years, which keeps
// every snapshot, and keeps the date arithmetic far from overflow. A
// day count multiplied into a time.Duration wrapped past 106,751 days
// into a negative age, which removed every snapshot.
const maxSnapshotAgeDays = 1_000_000

// SnapshotMaxAgeDays is how many days a snapshot is kept.
func (l *Loop) SnapshotMaxAgeDays() int {
	days := 0
	if l.Config != nil {
		days = l.Config.SnapshotMaxAgeDays
	}
	if days <= 0 {
		days = DefaultSnapshotMaxAgeDays
	}
	if days > maxSnapshotAgeDays {
		days = maxSnapshotAgeDays
	}
	return days
}

// PruneSnapshots removes from dir every snapshot taken before cutoff,
// and answers how many it removed. Only a capture's own files go, by the
// time in their name: the .gitignore beside them, and anything else
// somebody put there, stay.
func PruneSnapshots(dir string, cutoff time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		m := snapshotFileName.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		at, err := time.ParseInLocation("20060102-150405", m[1], time.Local)
		if err != nil || !at.Before(cutoff) {
			continue
		}
		if os.Remove(filepath.Join(dir, e.Name())) == nil {
			removed++
		}
	}
	return removed
}

// PruneAllSnapshots sweeps the snapshot directory of every
// conversation's working directory, archived and background ones
// included, and of home, where a conversation with no working directory
// keeps them ("" leaves that one alone), for snapshots past
// SnapshotMaxAgeDays at now. It answers how many it removed.
func (l *Loop) PruneAllSnapshots(now time.Time, home string) int {
	dirs := map[string]bool{}
	add := func(workdir string) {
		if workdir == "" {
			return
		}
		if dir, err := SnapshotDir(workdir); err == nil {
			dirs[filepath.Clean(dir)] = true
		}
	}
	add(home)
	add(l.GetProjectDir())
	if l.Store != nil {
		for _, s := range l.Store.AllSessions() {
			add(l.SessionDir(s.ID))
		}
	}
	// The apps tool's pictures, one directory per conversation, kept
	// apart from every workspace (see AppsTool.saveShot).
	if l.AppsSnapshots != "" {
		if entries, err := os.ReadDir(l.AppsSnapshots); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					dirs[filepath.Join(l.AppsSnapshots, e.Name())] = true
				}
			}
		}
	}
	cutoff := now.AddDate(0, 0, -l.SnapshotMaxAgeDays())
	removed := 0
	for dir := range dirs {
		removed += PruneSnapshots(dir, cutoff)
	}
	return removed
}
