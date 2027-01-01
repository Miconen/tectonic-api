package handlers

import (
	"testing"

	"tectonic-api/database"
)

func row(id, value int32, user string) database.GetBossRecordsRow {
	return database.GetBossRecordsRow{RecordID: id, Value: value, UserID: user}
}

func ids(ranking []rankedRecord) []int32 {
	out := make([]int32, len(ranking))
	for i, r := range ranking {
		out[i] = r.RecordID
	}
	return out
}

func equal(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRankBossSoloKeepsEachMembersBest(t *testing.T) {
	rows := []database.GetBossRecordsRow{
		row(1, 120, "a"),
		row(2, 100, "a"), // a's best
		row(3, 110, "b"),
	}
	got := ids(rankBoss(rows, true, false))
	if want := []int32{2, 3}; !equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankBossTeamCountsEveryRecord(t *testing.T) {
	rows := []database.GetBossRecordsRow{
		row(1, 120, "a"), row(1, 120, "b"),
		row(2, 100, "a"), row(2, 100, "c"),
	}
	ranking := rankBoss(rows, false, false)
	if got, want := ids(ranking), []int32{2, 1}; !equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(ranking[0].UserIDs) != 2 {
		t.Fatalf("team record should keep both members, got %v", ranking[0].UserIDs)
	}
}

func TestRankBossHigherIsBetter(t *testing.T) {
	rows := []database.GetBossRecordsRow{row(1, 50, "a"), row(2, 80, "b")}
	if got, want := ids(rankBoss(rows, true, true)), []int32{2, 1}; !equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRankBossTiesGoToTheOlderRecord(t *testing.T) {
	rows := []database.GetBossRecordsRow{row(5, 100, "b"), row(3, 100, "a"), row(4, 100, "c")}
	if got, want := ids(rankBoss(rows, true, false)), []int32{3, 4, 5}; !equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPreviewSlotsIn(t *testing.T) {
	rows := []database.GetBossRecordsRow{row(1, 90, "a"), row(2, 110, "b"), row(3, 130, "c")}

	cases := []struct {
		name  string
		value int32
		user  string
		want  int
	}{
		{"new #1", 80, "d", 1},
		{"between", 100, "d", 2},
		{"tie ranks behind the holder", 110, "d", 3},
		{"last", 200, "d", 4},
		{"beats own PB", 85, "b", 1},
		{"worse than own PB does not rank", 120, "b", 0},
		{"equal to own PB does not rank", 110, "b", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ranking := rankBoss(withRecord(rows, previewRecordID, c.value, []string{c.user}), true, false)
			if got := positionOf(ranking, previewRecordID); got != c.want {
				t.Fatalf("position %d, want %d (ranking %v)", got, c.want, ids(ranking))
			}
		})
	}
}

func TestPreviewMatchesInsert(t *testing.T) {
	// A saved record gets the next ID; the preview must land in the same spot.
	rows := []database.GetBossRecordsRow{row(1, 90, "a"), row(2, 110, "b"), row(3, 110, "c")}
	for _, v := range []int32{80, 90, 100, 110, 120} {
		preview := positionOf(rankBoss(withRecord(rows, previewRecordID, v, []string{"d"}), true, false), previewRecordID)
		saved := positionOf(rankBoss(withRecord(rows, 4, v, []string{"d"}), true, false), 4)
		if preview != saved {
			t.Fatalf("value %d: preview %d, saved %d", v, preview, saved)
		}
	}
}

func TestWithoutRecord(t *testing.T) {
	rows := []database.GetBossRecordsRow{row(1, 90, "a"), row(2, 80, "b"), row(2, 80, "c")}
	if got := withoutRecord(rows, 2); len(got) != 1 || got[0].RecordID != 1 {
		t.Fatalf("got %v", got)
	}
}
