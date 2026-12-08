package diagnostics

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Session retention defaults. A session directory holds capture.jsonl plus
// optional frames, HUD crops and replay; one long match reaches the 64 MiB
// capture-log cap, so an always-on recorder grows the debug directory without
// bound unless old sessions are removed.
const (
	// DefaultSessionRetention is how many session directories are kept.
	DefaultSessionRetention = 8
	// DefaultSessionBytes caps the total size of the kept sessions. Whichever
	// limit is reached first removes the oldest session.
	DefaultSessionBytes = int64(512 << 20)
	// sessionPrefix is the directory prefix created by New.
	sessionPrefix = "session-"
)

// SessionRetention is the retention policy for recorded sessions. Zero values
// mean "keep everything", so a caller must opt in explicitly.
type SessionRetention struct {
	KeepSessions int
	MaxBytes     int64
}

// PruneSessions removes the oldest session directories under root until both
// limits hold. It only ever deletes directories named session-* that it can
// enumerate, never a file the timer did not create, and it skips a directory
// that is still being written (modified within the last minute).
//
// It returns how many directories were removed and how many bytes were freed.
func PruneSessions(root string, policy SessionRetention) (removed int, freed int64) {
	if policy.KeepSessions <= 0 && policy.MaxBytes <= 0 {
		return 0, 0
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, 0
	}
	type session struct {
		path    string
		started time.Time
		size    int64
		active  bool
	}
	var sessions []session
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), sessionPrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		path := filepath.Join(root, e.Name())
		// A session still receiving frames must not be removed underneath the
		// recorder.
		active := time.Since(info.ModTime()) < time.Minute
		sessions = append(sessions, session{
			path:    path,
			started: sessionStart(e.Name(), info.ModTime()),
			size:    dirSize(path),
			active:  active,
		})
	}
	// Newest first: the survivors are chosen from the front, so the oldest
	// sessions are the ones that fall off the end.
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].started.After(sessions[j].started) })

	// Select survivors first, then delete. Deciding while walking newest-first
	// would remove the newest session whenever the total already exceeds the
	// byte limit, even though dropping the oldest one is what satisfies it.
	keep := make([]bool, len(sessions))
	kept, running := 0, int64(0)
	for i, s := range sessions {
		fitsCount := policy.KeepSessions <= 0 || kept < policy.KeepSessions
		fitsBytes := policy.MaxBytes <= 0 || running+s.size <= policy.MaxBytes
		if fitsCount && fitsBytes {
			keep[i] = true
			kept++
			running += s.size
		}
	}
	for i, s := range sessions {
		if keep[i] {
			continue
		}
		if s.active {
			// Never delete a session that may still be recording.
			continue
		}
		if err := os.RemoveAll(s.path); err != nil {
			continue
		}
		removed++
		freed += s.size
	}
	return removed, freed
}

// sessionStart reads the timestamp New embeds in the directory name
// (session-20060102-150405-XXXX). Directory mtime changes whenever a file
// inside is written, so the name is the stable ordering key; mtime is only the
// fallback for a directory that was renamed.
func sessionStart(name string, fallback time.Time) time.Time {
	rest := strings.TrimPrefix(name, sessionPrefix)
	// MkdirTemp appends a random suffix after the timestamp.
	if i := strings.Index(rest, "-"); i > 0 {
		if j := strings.Index(rest[i+1:], "-"); j > 0 {
			stamp := rest[:i+1+j]
			if t, err := time.ParseInLocation("20060102-150405", stamp, time.Local); err == nil {
				return t
			}
		}
	}
	return fallback
}

// dirSize sums the regular files under dir. Unreadable entries count as zero
// rather than failing the whole prune.
func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			total += info.Size()
		}
		return nil
	})
	return total
}
