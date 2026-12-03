package glance

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFetchAgendaEventsExpandsRecurrenceAndFilters(t *testing.T) {
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.Local)
	until := startOfLocalDay(now).AddDate(0, 0, 7)
	utc := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

	lectureStart := time.Date(2026, 10, 1, 14, 0, 0, 0, time.Local) // weekly on Thursdays
	ics := fmt.Sprintf(`BEGIN:VCALENDAR
VERSION:2.0
BEGIN:VEVENT
DTSTAMP:20261001T000000Z
UID:lecture
SUMMARY:EECE Lecture
LOCATION:MCLD 202
DTSTART:%s
DTEND:%s
RRULE:FREQ=WEEKLY;COUNT=10
END:VEVENT
BEGIN:VEVENT
DTSTAMP:20261001T000000Z
UID:holiday
SUMMARY:Reading break
DTSTART;VALUE=DATE:20261016
DTEND;VALUE=DATE:20261017
END:VEVENT
BEGIN:VEVENT
DTSTAMP:20261001T000000Z
UID:cancelled
SUMMARY:Cancelled meeting
STATUS:CANCELLED
DTSTART:%s
DTEND:%s
END:VEVENT
BEGIN:VEVENT
DTSTAMP:20261001T000000Z
UID:past
SUMMARY:Already over
DTSTART:%s
DTEND:%s
END:VEVENT
END:VCALENDAR
`,
		utc(lectureStart), utc(lectureStart.Add(90*time.Minute)),
		utc(now.Add(2*time.Hour)), utc(now.Add(3*time.Hour)),
		utc(now.Add(-3*time.Hour)), utc(now.Add(-2*time.Hour)),
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(ics))
	}))
	defer server.Close()

	events, err := fetchAgendaEvents(agendaCalendar{URL: server.URL}, now, until, "15:04")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	titles := map[string]agendaEvent{}
	for _, e := range events {
		titles[e.Title] = e
	}

	if len(events) != 2 {
		t.Fatalf("got %d events %v, want 2 (one lecture occurrence + reading break)", len(events), titles)
	}

	lecture, ok := titles["EECE Lecture"]
	if !ok {
		t.Fatal("recurring lecture was not expanded into the range")
	}
	if want := time.Date(2026, 10, 15, 14, 0, 0, 0, time.Local); !lecture.Start.Equal(want) {
		t.Errorf("lecture starts %v, want %v", lecture.Start, want)
	}
	if lecture.TimeLabel() != "14:00–15:30" {
		t.Errorf("lecture time label = %q", lecture.TimeLabel())
	}

	if holiday, ok := titles["Reading break"]; !ok || !holiday.AllDay || holiday.TimeLabel() != "all day" {
		t.Errorf("all-day event missing or not marked all day: %+v", holiday)
	}

	sortAgendaEvents(events)
	days := groupAgendaEventsByDay(events, now, 7, false)
	if len(days) != 2 || days[0].Label != "Tomorrow" {
		t.Errorf("unexpected day grouping: %+v", days)
	}

	// Cards style lists every day, including empty ones, starting with today
	cards := groupAgendaEventsByDay(events, now, 7, true)
	if len(cards) != 7 {
		t.Fatalf("got %d day cards, want 7", len(cards))
	}
	if !cards[0].IsToday || len(cards[0].Events) != 0 {
		t.Errorf("first card should be an empty today: %+v", cards[0])
	}
	if len(cards[1].Events) != 1 || cards[1].Events[0].Title != "EECE Lecture" {
		t.Errorf("tomorrow's card should hold the lecture: %+v", cards[1])
	}
	if !cards[4].IsWeekend || cards[4].Weekday != "Sun" {
		t.Errorf("Oct 18 should be a weekend Sunday card: %+v", cards[4])
	}
}

func TestFindMeetingLink(t *testing.T) {
	cases := []struct {
		name         string
		fields       []string
		wantURL      string
		wantProvider string
	}{
		{"google conference field wins", []string{"https://meet.google.com/abc-defg-hij", "", "", "Zoom: https://us02web.zoom.us/j/123"}, "https://meet.google.com/abc-defg-hij", "Google Meet"},
		{"zoom in description with trailing punctuation", []string{"", "", "Room 101", "Join here (https://ubc.zoom.us/j/9876543210?pwd=abc)."}, "https://ubc.zoom.us/j/9876543210?pwd=abc", "Zoom"},
		{"zoom link as the location", []string{"", "", "https://zoom.us/my/someone", ""}, "https://zoom.us/my/someone", "Zoom"},
		{"teams in html description", []string{"", "", "", `<a href="https://teams.microsoft.com/l/meetup-join/19%3ameeting">Join</a>`}, "https://teams.microsoft.com/l/meetup-join/19%3ameeting", "Teams"},
		{"ordinary links are not meetings", []string{"", "https://example.com/event", "", "Slides: https://docs.google.com/x"}, "", ""},
	}

	for _, c := range cases {
		url, provider := findMeetingLink(c.fields...)
		if url != c.wantURL || provider != c.wantProvider {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, url, provider, c.wantURL, c.wantProvider)
		}
	}
}

func TestCleanEventDescription(t *testing.T) {
	got := cleanEventDescription("Bring <b>laptop</b> &amp; notes<br>Agenda:<br><br>  - demo\n\n-::~:~::~:~:~:~::~:~::-\nJoin with Google Meet: https://meet.google.com/x\n-::~:~::~:~:~:~::~:~::-")
	want := "Bring laptop & notes\nAgenda:\n - demo"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	long := cleanEventDescription(strings.Repeat("a", maxDescriptionLength+50))
	if r := []rune(long); len(r) != maxDescriptionLength+1 || r[len(r)-1] != '…' {
		t.Errorf("long descriptions should be cut to %d characters plus an ellipsis, got %d", maxDescriptionLength, len(r))
	}
}
