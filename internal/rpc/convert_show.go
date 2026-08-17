package rpc

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	setlistv1 "github.com/mertdemirlicakmak/comic-set-tracker/gen/setlist/v1"
	"github.com/mertdemirlicakmak/comic-set-tracker/internal/store"
)

// The CHECK values from migrations/0001_schema.sql, as constants for the same
// reason the bit statuses are: a rename in the migration is a silent behaviour
// change here otherwise.
const (
	roomTypeClub      = "club"
	roomTypeBar       = "bar"
	roomTypeTheatre   = "theatre"
	roomTypeOpenMic   = "open_mic"
	roomTypeCorporate = "corporate"
	roomTypeOther     = "other"

	showTypeLineup  = "lineup"
	showTypeSolo    = "solo"
	showTypeOpenMic = "open_mic"
	showTypeTaping  = "taping"

	audienceUnder20 = "under_20"
	audience2050    = "20_50"
	audience50100   = "50_100"
	audience100250  = "100_250"
	audienceOver250 = "over_250"

	outcomeKilled = "killed"
	outcomeWorked = "worked"
	outcomeSoft   = "soft"
	outcomeDied   = "died"
	// Derived server-side from the setlist, never sent by a client
	// (spec §6.5). It is an ordinary row by the time it reaches the column.
	outcomeCut = "cut"
)

// civilDate is the wire layout for shows.date. A civil date, not a timestamp:
// a 23:30 gig belongs to the night it happened (spec §4.1).
const civilDate = "2006-01-02"

// dateToDB parses the wire's "YYYY-MM-DD" into a DATE parameter.
//
// protovalidate has already checked both the shape and, via a leap-year-aware
// CEL rule, that the date is a real one — so a failure here means the
// interceptor was bypassed, and the caller reports it on its own field.
func dateToDB(field, value string) (pgtype.Date, error) {
	t, err := time.Parse(civilDate, value)
	if err != nil {
		return pgtype.Date{}, invalidArgument(field, "must be a date in YYYY-MM-DD form")
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

// dateToProto renders a DATE column back onto the wire.
//
// An invalid (NULL) date cannot happen — the column is NOT NULL — and neither
// can an infinite one, which is why both collapse to "": there is no wire
// value for them, and Show.date's pattern would reject anything invented.
func dateToProto(d pgtype.Date) string {
	if !d.Valid || d.InfinityModifier != pgtype.Finite {
		return ""
	}
	return d.Time.Format(civilDate)
}

func roomTypeToProto(s string) (setlistv1.RoomType, error) {
	switch s {
	case roomTypeClub:
		return setlistv1.RoomType_ROOM_TYPE_CLUB, nil
	case roomTypeBar:
		return setlistv1.RoomType_ROOM_TYPE_BAR, nil
	case roomTypeTheatre:
		return setlistv1.RoomType_ROOM_TYPE_THEATRE, nil
	case roomTypeOpenMic:
		return setlistv1.RoomType_ROOM_TYPE_OPEN_MIC, nil
	case roomTypeCorporate:
		return setlistv1.RoomType_ROOM_TYPE_CORPORATE, nil
	case roomTypeOther:
		return setlistv1.RoomType_ROOM_TYPE_OTHER, nil
	default:
		return setlistv1.RoomType_ROOM_TYPE_UNSPECIFIED,
			fmt.Errorf("unrecognized room type %q", s)
	}
}

// roomTypeToDB maps the wire enum onto the room_type column. UNSPECIFIED is an
// error: callers resolve "leave unchanged" before calling.
func roomTypeToDB(t setlistv1.RoomType) (string, error) {
	switch t {
	case setlistv1.RoomType_ROOM_TYPE_CLUB:
		return roomTypeClub, nil
	case setlistv1.RoomType_ROOM_TYPE_BAR:
		return roomTypeBar, nil
	case setlistv1.RoomType_ROOM_TYPE_THEATRE:
		return roomTypeTheatre, nil
	case setlistv1.RoomType_ROOM_TYPE_OPEN_MIC:
		return roomTypeOpenMic, nil
	case setlistv1.RoomType_ROOM_TYPE_CORPORATE:
		return roomTypeCorporate, nil
	case setlistv1.RoomType_ROOM_TYPE_OTHER:
		return roomTypeOther, nil
	default:
		return "", fmt.Errorf("unrecognized room type %v", t)
	}
}

func showTypeToProto(s string) (setlistv1.ShowType, error) {
	switch s {
	case showTypeLineup:
		return setlistv1.ShowType_SHOW_TYPE_LINEUP, nil
	case showTypeSolo:
		return setlistv1.ShowType_SHOW_TYPE_SOLO, nil
	case showTypeOpenMic:
		return setlistv1.ShowType_SHOW_TYPE_OPEN_MIC, nil
	case showTypeTaping:
		return setlistv1.ShowType_SHOW_TYPE_TAPING, nil
	default:
		return setlistv1.ShowType_SHOW_TYPE_UNSPECIFIED,
			fmt.Errorf("unrecognized show type %q", s)
	}
}

func showTypeToDB(t setlistv1.ShowType) (string, error) {
	switch t {
	case setlistv1.ShowType_SHOW_TYPE_LINEUP:
		return showTypeLineup, nil
	case setlistv1.ShowType_SHOW_TYPE_SOLO:
		return showTypeSolo, nil
	case setlistv1.ShowType_SHOW_TYPE_OPEN_MIC:
		return showTypeOpenMic, nil
	case setlistv1.ShowType_SHOW_TYPE_TAPING:
		return showTypeTaping, nil
	default:
		return "", fmt.Errorf("unrecognized show type %v", t)
	}
}

// audienceToProto maps the nullable bucket column. NULL is absence, which is a
// legitimate state — the bucket is optional (spec §4.1) — so it returns a nil
// pointer rather than UNSPECIFIED-as-a-value.
func audienceToProto(s *string) (*setlistv1.AudienceSizeBucket, error) {
	if s == nil {
		return nil, nil
	}

	var bucket setlistv1.AudienceSizeBucket
	switch *s {
	case audienceUnder20:
		bucket = setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_UNDER_20
	case audience2050:
		bucket = setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_20_50
	case audience50100:
		bucket = setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_50_100
	case audience100250:
		bucket = setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_100_250
	case audienceOver250:
		bucket = setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_OVER_250
	default:
		return nil, fmt.Errorf("unrecognized audience size bucket %q", *s)
	}
	return &bucket, nil
}

// audienceToDB maps the wire enum onto the column. UNSPECIFIED returns a nil
// string, which is how UpdateShow clears the bucket (show.proto).
func audienceToDB(b setlistv1.AudienceSizeBucket) (*string, error) {
	var s string
	switch b {
	case setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_UNSPECIFIED:
		return nil, nil
	case setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_UNDER_20:
		s = audienceUnder20
	case setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_20_50:
		s = audience2050
	case setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_50_100:
		s = audience50100
	case setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_100_250:
		s = audience100250
	case setlistv1.AudienceSizeBucket_AUDIENCE_SIZE_BUCKET_OVER_250:
		s = audienceOver250
	default:
		return nil, fmt.Errorf("unrecognized audience size bucket %v", b)
	}
	return &s, nil
}

func outcomeToProto(s string) (setlistv1.Outcome, error) {
	switch s {
	case outcomeKilled:
		return setlistv1.Outcome_OUTCOME_KILLED, nil
	case outcomeWorked:
		return setlistv1.Outcome_OUTCOME_WORKED, nil
	case outcomeSoft:
		return setlistv1.Outcome_OUTCOME_SOFT, nil
	case outcomeDied:
		return setlistv1.Outcome_OUTCOME_DIED, nil
	case outcomeCut:
		return setlistv1.Outcome_OUTCOME_CUT, nil
	default:
		return setlistv1.Outcome_OUTCOME_UNSPECIFIED,
			fmt.Errorf("unrecognized outcome %q", s)
	}
}

// outcomeToDB maps a LOGGED outcome onto the column. CUT is rejected here as
// well as in-schema (LogEntry.outcome's not_in): the proto is the gate a
// client meets, and this is the one that still holds if the interceptor is
// ever bypassed. Cut rows are written from outcomeCut directly, not through
// this function.
func outcomeToDB(o setlistv1.Outcome) (string, error) {
	switch o {
	case setlistv1.Outcome_OUTCOME_KILLED:
		return outcomeKilled, nil
	case setlistv1.Outcome_OUTCOME_WORKED:
		return outcomeWorked, nil
	case setlistv1.Outcome_OUTCOME_SOFT:
		return outcomeSoft, nil
	case setlistv1.Outcome_OUTCOME_DIED:
		return outcomeDied, nil
	default:
		return "", fmt.Errorf("unrecognized outcome %v", o)
	}
}

func venueToProto(row store.Venue) (*setlistv1.Venue, error) {
	roomType, err := roomTypeToProto(row.RoomType)
	if err != nil {
		return nil, err
	}
	return &setlistv1.Venue{
		Id:       row.ID.String(),
		Name:     row.Name,
		City:     row.City,
		RoomType: roomType,
		Notes:    row.Notes,
	}, nil
}

// listVenueRowsToProto handles ListVenues' projection, which carries the
// folded name alongside the row. The extra column is the pagination cursor and
// never reaches the wire (compare listTagRowToProto).
func listVenueRowsToProto(rows []store.ListVenuesRow) ([]*setlistv1.Venue, error) {
	venues := make([]*setlistv1.Venue, 0, len(rows))
	for _, row := range rows {
		venue, err := venueToProto(store.Venue{
			ID:       row.ID,
			Name:     row.Name,
			City:     row.City,
			RoomType: row.RoomType,
			Notes:    row.Notes,
		})
		if err != nil {
			return nil, err
		}
		venues = append(venues, venue)
	}
	return venues, nil
}

// showToProto returns an error rather than a half-filled Show: an unrecognized
// show type or bucket is a broken invariant that must surface as internal, not
// as a blank field on a 200 response.
//
// log_idempotency_key is deliberately NOT on the wire. It is a server-side
// concurrency record, and exposing it would invite a client to send it back.
func showToProto(row store.Show) (*setlistv1.Show, error) {
	showType, err := showTypeToProto(row.ShowType)
	if err != nil {
		return nil, err
	}
	audience, err := audienceToProto(row.AudienceSizeBucket)
	if err != nil {
		return nil, err
	}

	var setlistID *string
	if row.SetlistID != nil {
		id := row.SetlistID.String()
		setlistID = &id
	}

	return &setlistv1.Show{
		Id:                 row.ID.String(),
		VenueId:            row.VenueID.String(),
		SetlistId:          setlistID,
		Date:               dateToProto(row.Date),
		ShowType:           showType,
		SlotDurationSec:    row.SlotDurationSec,
		AudienceSizeBucket: audience,
		Notes:              row.Notes,
		// The key that wrote the log IS the logged flag: v1 allows one log per
		// show and LogShow stamps the key in the same statement that attaches
		// the setlist, so the column is set exactly when performances exist.
		Logged: row.LogIdempotencyKey != nil,
	}, nil
}

func showsToProto(rows []store.Show) ([]*setlistv1.Show, error) {
	shows := make([]*setlistv1.Show, 0, len(rows))
	for _, row := range rows {
		show, err := showToProto(row)
		if err != nil {
			return nil, err
		}
		shows = append(shows, show)
	}
	return shows, nil
}

func performanceToProto(row store.Performance) (*setlistv1.Performance, error) {
	outcome, err := outcomeToProto(row.Outcome)
	if err != nil {
		return nil, err
	}
	return &setlistv1.Performance{
		Id:                row.ID.String(),
		ShowId:            row.ShowID.String(),
		BitId:             row.BitID.String(),
		BitVersionId:      row.BitVersionID.String(),
		Position:          row.Position,
		Outcome:           outcome,
		ActualDurationSec: row.ActualDurationSec,
		Note:              row.Note,
	}, nil
}

func performancesToProto(rows []store.Performance) ([]*setlistv1.Performance, error) {
	performances := make([]*setlistv1.Performance, 0, len(rows))
	for _, row := range rows {
		performance, err := performanceToProto(row)
		if err != nil {
			return nil, err
		}
		performances = append(performances, performance)
	}
	return performances, nil
}
