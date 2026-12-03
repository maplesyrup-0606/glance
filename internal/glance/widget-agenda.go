package glance

import (
	"context"
	"errors"
	"fmt"
	"html"
	"html/template"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/apognu/gocal"
)

var agendaWidgetTemplate = mustParseTemplate("agenda.html", "widget-base.html")

type agendaWidget struct {
	widgetBase `yaml:",inline"`
	Calendars  []agendaCalendar `yaml:"calendars"`
	Days       int              `yaml:"days"`
	Limit      int              `yaml:"limit"`
	HourFormat string           `yaml:"hour-format"`
	Style      string           `yaml:"style"`
	// Cards style only: events shown per day before collapsing into "+N more"
	EventsPerCard int         `yaml:"events-per-card"`
	Schedule      []agendaDay `yaml:"-"`
	timeLayout    string
}

type agendaCalendar struct {
	URL   string         `yaml:"url"`
	Name  string         `yaml:"name"`
	Color *hslColorField `yaml:"color"`
}

type agendaDay struct {
	Label     string
	Weekday   string
	DayNumber int
	Month     string
	IsToday   bool
	IsWeekend bool
	Events    []agendaEvent
	Hidden    int
	date      time.Time
}

type agendaEvent struct {
	Title    string
	Location string
	Start    time.Time
	End      time.Time
	AllDay   bool
	Ongoing  bool
	Color    *hslColorField
	Calendar string
	IsNext   bool
	// Shown in the hover popover
	Description     string
	MeetingURL      string
	MeetingProvider string
	timeLayout      string
}

// Short name for the pill shown on the event, e.g. "Meet" for Google Meet
func (e agendaEvent) MeetingLabel() string {
	if label, ok := strings.CutPrefix(e.MeetingProvider, "Google "); ok {
		return label
	}
	return e.MeetingProvider
}

func (e agendaEvent) HasDetails() bool {
	return e.Description != "" || e.MeetingURL != "" || e.Location != ""
}

func (e agendaEvent) TimeLabel() string {
	if e.AllDay {
		return "all day"
	}

	return e.Start.Format(e.timeLayout) + "–" + e.End.Format(e.timeLayout)
}

func (widget *agendaWidget) initialize() error {
	widget.withTitle("Agenda").withCacheDuration(15 * time.Minute)

	if len(widget.Calendars) == 0 {
		return errors.New("no calendars specified")
	}

	for i := range widget.Calendars {
		if widget.Calendars[i].URL == "" {
			return fmt.Errorf("calendar #%d has no url", i+1)
		}
	}

	if widget.Days <= 0 {
		widget.Days = 7
	}

	if widget.Limit <= 0 {
		widget.Limit = 15
	}

	switch widget.Style {
	case "", "list", "cards":
	default:
		return errors.New("style must be either list or cards")
	}

	if widget.EventsPerCard <= 0 {
		widget.EventsPerCard = 4
	}

	switch widget.HourFormat {
	case "", "12h":
		widget.timeLayout = "3:04pm"
	case "24h":
		widget.timeLayout = "15:04"
	default:
		return errors.New("hour-format must be either 12h or 24h")
	}

	return nil
}

func (widget *agendaWidget) update(ctx context.Context) {
	now := time.Now()
	until := startOfLocalDay(now).AddDate(0, 0, widget.Days)

	task := func(calendar agendaCalendar) ([]agendaEvent, error) {
		return fetchAgendaEvents(calendar, now, until, widget.timeLayout)
	}

	results, errs, err := workerPoolDo(newJob(task, widget.Calendars))
	if err != nil {
		widget.canContinueUpdateAfterHandlingErr(err)
		return
	}

	var events []agendaEvent
	var failed int

	for i := range results {
		if errs[i] != nil {
			failed++
			slog.Error("Failed to fetch calendar", "calendar", widget.Calendars[i].Name, "error", errs[i])
			continue
		}

		events = append(events, results[i]...)
	}

	if failed == len(widget.Calendars) {
		widget.canContinueUpdateAfterHandlingErr(errNoContent)
		return
	}

	if failed > 0 {
		err = fmt.Errorf("%w: could not fetch %d calendar(s)", errPartialContent, failed)
	}

	if !widget.canContinueUpdateAfterHandlingErr(err) {
		return
	}

	sortAgendaEvents(events)

	for i := range events {
		if !events[i].Ongoing && !events[i].AllDay {
			// Only counts down when the next event is today
			events[i].IsNext = startOfLocalDay(events[i].Start).Equal(startOfLocalDay(now))
			break
		}
	}

	if widget.Style != "cards" {
		if len(events) > widget.Limit {
			events = events[:widget.Limit]
		}

		widget.Schedule = groupAgendaEventsByDay(events, now, widget.Days, false)
		return
	}

	schedule := groupAgendaEventsByDay(events, now, widget.Days, true)
	for i := range schedule {
		if len(schedule[i].Events) > widget.EventsPerCard {
			schedule[i].Hidden = len(schedule[i].Events) - widget.EventsPerCard
			schedule[i].Events = schedule[i].Events[:widget.EventsPerCard]
		}
	}

	widget.Schedule = schedule
}

func (widget *agendaWidget) Render() template.HTML {
	return widget.renderTemplate(widget, agendaWidgetTemplate)
}

func fetchAgendaEvents(calendar agendaCalendar, now, until time.Time, timeLayout string) ([]agendaEvent, error) {
	request, err := http.NewRequest("GET", calendar.URL, nil)
	if err != nil {
		return nil, err
	}

	response, err := defaultHTTPClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code %d", response.StatusCode)
	}

	// Start a day back so that events which began earlier but are still running are included
	from := now.AddDate(0, 0, -1)

	parser := gocal.NewParser(response.Body)
	parser.Start, parser.End = &from, &until
	parser.AllDayEventsTZ = time.Local
	parser.Strict.Mode = gocal.StrictModeFailEvent
	// Edited occurrences of a recurring event share its UID and come after it
	parser.Duplicate.Mode = gocal.DuplicateModeKeepLast

	if err := parser.Parse(); err != nil {
		return nil, fmt.Errorf("parsing calendar: %w", err)
	}

	events := make([]agendaEvent, 0, len(parser.Events))

	for i := range parser.Events {
		e := &parser.Events[i]

		if e.Start == nil || e.Status == "CANCELLED" {
			continue
		}

		start := e.Start.In(time.Local)
		end := start

		if e.End != nil {
			end = e.End.In(time.Local)
		} else if e.Duration != nil {
			end = start.Add(*e.Duration)
		}

		if !end.After(now) || !start.Before(until) {
			continue
		}

		meetingURL, meetingProvider := findMeetingLink(e.CustomAttributes["X-GOOGLE-CONFERENCE"], e.URL, e.Location, e.Description)
		location := strings.TrimSpace(e.Location)
		// A bare link as the location (common for Zoom) is shown as the join button instead
		if strings.HasPrefix(location, "http://") || strings.HasPrefix(location, "https://") {
			location = ""
		}

		events = append(events, agendaEvent{
			Title:           e.Summary,
			Location:        location,
			Description:     cleanEventDescription(e.Description),
			MeetingURL:      meetingURL,
			MeetingProvider: meetingProvider,
			Start:           start,
			End:             end,
			AllDay:          e.RawStart.Params["VALUE"] == "DATE" || len(e.RawStart.Value) == len("20060102"),
			Ongoing:         !start.After(now),
			Color:           calendar.Color,
			Calendar:        calendar.Name,
			timeLayout:      timeLayout,
		})
	}

	return events, nil
}

var (
	urlPattern            = regexp.MustCompile(`https?://[^\s<>"']+`)
	htmlLineBreakPattern  = regexp.MustCompile(`(?i)<br\s*/?>|</p>|</div>|</li>`)
	htmlTagPattern        = regexp.MustCompile(`<[^>]*>`)
	whitespacePattern     = regexp.MustCompile(`[ \t]+`)
	blankLinesPattern     = regexp.MustCompile(`\n\s*\n+`)
	googleMeetInfoPattern = regexp.MustCompile(`(?s)-::~:~::~.*?-::~:~::~[:~-]*`)
)

var meetingProviders = []struct {
	name  string
	hosts []string
}{
	{"Google Meet", []string{"meet.google.com"}},
	{"Zoom", []string{"zoom.us/j/", "zoom.us/my/", "zoom.us/w/", "zoomgov.com/j/"}},
	{"Teams", []string{"teams.microsoft.com/l/meetup-join", "teams.live.com/meet"}},
	{"Webex", []string{"webex.com/meet", "webex.com/join", ".webex.com/"}},
}

// Returns the first video call link found in the given fields, in order of preference
func findMeetingLink(fields ...string) (string, string) {
	for _, field := range fields {
		for _, link := range urlPattern.FindAllString(html.UnescapeString(field), -1) {
			link = strings.TrimRight(link, ".,;:)]}>")
			for _, provider := range meetingProviders {
				for _, host := range provider.hosts {
					if strings.Contains(link, host) {
						return link, provider.name
					}
				}
			}
		}
	}

	return "", ""
}

const maxDescriptionLength = 280

// Google stores descriptions as HTML and appends a block of meeting dial-in details; reduce it
// to short plain text for the popover
func cleanEventDescription(description string) string {
	text := googleMeetInfoPattern.ReplaceAllString(description, "")
	text = htmlLineBreakPattern.ReplaceAllString(text, "\n")
	text = htmlTagPattern.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = whitespacePattern.ReplaceAllString(text, " ")
	text = blankLinesPattern.ReplaceAllString(text, "\n")
	text = strings.TrimSpace(text)

	if runes := []rune(text); len(runes) > maxDescriptionLength {
		text = strings.TrimSpace(string(runes[:maxDescriptionLength])) + "…"
	}

	return text
}

func sortAgendaEvents(events []agendaEvent) {
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].Start.Equal(events[j].Start) {
			return events[i].Start.Before(events[j].Start)
		}

		// All-day events first within the same start time
		return events[i].AllDay && !events[j].AllDay
	})
}

// Expects events to already be sorted with sortAgendaEvents. With includeEmpty, every
// one of the next `days` days gets an entry, even when nothing is scheduled on it.
func groupAgendaEventsByDay(events []agendaEvent, now time.Time, days int, includeEmpty bool) []agendaDay {
	today := startOfLocalDay(now)
	schedule := make([]agendaDay, 0, days)

	if includeEmpty {
		for d := range days {
			schedule = append(schedule, newAgendaDay(today.AddDate(0, 0, d), today))
		}
	}

	for _, event := range events {
		// Events that started on an earlier day but are still running are listed under today
		day := startOfLocalDay(event.Start)
		if day.Before(today) {
			day = today
		}

		if includeEmpty {
			for i := range schedule {
				if schedule[i].date.Equal(day) {
					schedule[i].Events = append(schedule[i].Events, event)
					break
				}
			}

			continue
		}

		if len(schedule) == 0 || !schedule[len(schedule)-1].date.Equal(day) {
			schedule = append(schedule, newAgendaDay(day, today))
		}

		schedule[len(schedule)-1].Events = append(schedule[len(schedule)-1].Events, event)
	}

	return schedule
}

func newAgendaDay(day, today time.Time) agendaDay {
	var label string
	switch {
	case day.Equal(today):
		label = "Today"
	case day.Equal(today.AddDate(0, 0, 1)):
		label = "Tomorrow"
	default:
		label = day.Format("Mon, Jan 2")
	}

	return agendaDay{
		Label:     label,
		Weekday:   day.Format("Mon"),
		DayNumber: day.Day(),
		Month:     day.Format("Jan"),
		IsToday:   day.Equal(today),
		IsWeekend: day.Weekday() == time.Saturday || day.Weekday() == time.Sunday,
		date:      day,
	}
}

func startOfLocalDay(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}
