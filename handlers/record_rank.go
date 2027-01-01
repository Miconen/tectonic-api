package handlers

import (
	"math"
	"sort"
	"time"

	"tectonic-api/database"
)

// rankedRecord is one record on a boss's ranking.
type rankedRecord struct {
	RecordID int32
	Value    int32
	Date     time.Time
	UserIDs  []string
}

// previewRecordID stands in for a record that isn't saved yet. It is the
// highest ID, so a preview ties the way a saved record would: behind the
// records that already hold that value.
const previewRecordID = math.MaxInt32

// rankBoss orders a boss's records best first, the way the board does. A solo
// boss counts only each member's best record; a team boss counts every
// record. Ties go to the older record (the lower ID).
func rankBoss(rows []database.GetBossRecordsRow, solo, higherIsBetter bool) []rankedRecord {
	byID := make(map[int32]*rankedRecord)
	var order []int32
	for _, row := range rows {
		r, ok := byID[row.RecordID]
		if !ok {
			r = &rankedRecord{RecordID: row.RecordID, Value: row.Value}
			if row.Date.Valid {
				r.Date = row.Date.Time
			}
			byID[row.RecordID] = r
			order = append(order, row.RecordID)
		}
		r.UserIDs = append(r.UserIDs, row.UserID)
	}

	better := func(a, b *rankedRecord) bool {
		if a.Value != b.Value {
			return isBetter(a.Value, b.Value, higherIsBetter)
		}
		return a.RecordID < b.RecordID
	}

	var eligible []rankedRecord
	if solo {
		best := make(map[string]*rankedRecord)
		var users []string
		for _, id := range order {
			r := byID[id]
			user := r.UserIDs[0]
			cur, ok := best[user]
			if !ok {
				users = append(users, user)
			}
			if !ok || better(r, cur) {
				best[user] = r
			}
		}
		for _, u := range users {
			eligible = append(eligible, *best[u])
		}
	} else {
		for _, id := range order {
			eligible = append(eligible, *byID[id])
		}
	}

	sort.Slice(eligible, func(i, j int) bool { return better(&eligible[i], &eligible[j]) })
	return eligible
}

// positionOf returns the record's 1-based position in ranking, or 0 if it
// isn't ranked (a solo member already has a better record).
func positionOf(ranking []rankedRecord, recordID int32) int {
	for i, r := range ranking {
		if r.RecordID == recordID {
			return i + 1
		}
	}
	return 0
}

// withoutRecord returns rows minus those of one record.
func withoutRecord(rows []database.GetBossRecordsRow, recordID int32) []database.GetBossRecordsRow {
	out := make([]database.GetBossRecordsRow, 0, len(rows))
	for _, row := range rows {
		if row.RecordID != recordID {
			out = append(out, row)
		}
	}
	return out
}

// withRecord returns rows plus one record for the given team.
func withRecord(rows []database.GetBossRecordsRow, recordID, value int32, userIDs []string) []database.GetBossRecordsRow {
	out := append([]database.GetBossRecordsRow{}, rows...)
	for _, u := range userIDs {
		out = append(out, database.GetBossRecordsRow{RecordID: recordID, Value: value, UserID: u})
	}
	return out
}

func isBetter(a, b int32, higherIsBetter bool) bool {
	if higherIsBetter {
		return a > b
	}
	return a < b
}
