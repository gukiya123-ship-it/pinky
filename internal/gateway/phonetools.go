package gateway

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/DIYgod/pinky/internal/driver"
)

// This file is the agent-facing side of the phone's own services: alarms and
// timers, the calendar, contacts, texts, notifications, and the volume and
// settings panels, all without a tap on the screen (driver.PhoneTools). They
// run in Pinky's app on the phone; where it is not installed, or on an
// iPhone, the tool says so and the agent taps the app instead.

// AlarmRequest is phone_set_alarm.
type AlarmRequest struct {
	Call
	Kind    string // alarm (default) or timer
	Hour    int
	Minute  int
	Days    []int // 1 Monday to 7 Sunday
	Label   string
	Seconds int
}

// CalendarRequest is phone_add_calendar_event.
type CalendarRequest struct {
	Call
	Title       string
	StartMS     int64
	EndMS       int64
	AllDay      bool
	Location    string
	Description string
	CalendarID  int64
	ReminderMin int // minutes before; -1 for none
}

// ContactsRequest is phone_search_contacts.
type ContactsRequest struct {
	Call
	Query string
	Limit int
}

// MessagesRequest is phone_read_sms.
type MessagesRequest struct {
	Call
	Address string
	SinceMS int64
	Limit   int
}

// NotificationsRequest is phone_read_notifications.
type NotificationsRequest struct {
	Call
	Package string
	SinceMS int64
	Limit   int
}

// PhoneSystemRequest is phone_system_control: the volume, the ringer, the
// torch, the media controls, the clipboard, a panel, or the phone's state.
type PhoneSystemRequest struct {
	Call
	Action string
	Stream string
	Level  *int
	Change int
	Mute   bool
	Panel  string
	Ringer string
	On     bool
	Media  string
	Text   string
}

// CallLogRequest is phone_read_call_log.
type CallLogRequest struct {
	Call
	Kind    string
	SinceMS int64
	Limit   int
}

// CalendarReadRequest is phone_read_calendar.
type CalendarReadRequest struct {
	Call
	StartMS int64
	EndMS   int64
	Limit   int
}

// SendSMSRequest is phone_send_sms.
type SendSMSRequest struct {
	Call
	To   string
	Body string
}

// AppUsageRequest is phone_app_usage.
type AppUsageRequest struct {
	Call
	StartMS int64
	EndMS   int64
	Limit   int
}

// phoneTools runs one of the phone's own services on the session's phone:
// the lease, the lock and the person's rules first, then the driver, and
// changing says the call changes the phone, which the person's rules may ask
// about. fn builds the result from the phone's answer.
func (s *Session) phoneTools(ctx context.Context, call Call, changing bool,
	fn func(context.Context, driver.PhoneTools) (*Result, error)) *Result {
	l, res := s.acquire(call.Device)
	if res != nil {
		return res
	}
	defer s.done(l)
	g := s.g
	ctx, cancel := g.callCtx(ctx, l)
	defer cancel()
	if res := g.gate(l, call.ApprovalID, changing); res != nil {
		return g.finish(l, res)
	}
	d := l.dev
	dev := g.driverOf(d)
	if dev == nil {
		return g.finish(l, errResult(ErrDeviceOffline, "%s is offline.", d.name()))
	}
	pt, ok := dev.(driver.PhoneTools)
	if !ok {
		return g.finish(l, errResult(ErrUnsupported, "%s cannot do this without a tap: Pinky's app on the phone does it, "+
			"and this phone has none answering. Install it from Pinky (Add phone offers it) and open it once, "+
			"then tap the app instead.", d.name()))
	}
	out, err := fn(ctx, pt)
	if err != nil {
		return g.finish(l, g.phoneToolsError(err))
	}
	out.Device, out.DeviceName = d.id, d.name()
	return g.finish(l, out)
}

// phoneToolsError turns what the phone's app answered into a result an agent
// can act on: a permission the person must grant, a phone that cannot do it
// without the app, or a failure.
func (g *Gateway) phoneToolsError(err error) *Result {
	trim := func(sentinel error) string {
		return strings.TrimSpace(strings.TrimPrefix(err.Error(), sentinel.Error()+":"))
	}
	switch {
	case errors.Is(err, driver.ErrNeedsPermission):
		return errResult(ErrUnsupported, "%s Nothing was done.", trim(driver.ErrNeedsPermission))
	case errors.Is(err, driver.ErrUnsupported):
		return errResult(ErrUnsupported, "%s", trim(driver.ErrUnsupported))
	case errors.Is(err, driver.ErrNotFound):
		return errResult(ErrNotFound, "%s", trim(driver.ErrNotFound))
	}
	return errResult(ErrInternal, "The phone failed: %s", err.Error())
}

// SetAlarm implements phone_set_alarm: an alarm in the clock app, or a
// countdown timer, without opening it.
func (s *Session) SetAlarm(ctx context.Context, req AlarmRequest) *Result {
	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	if req.Kind == "" {
		req.Kind = "alarm"
	}
	switch req.Kind {
	case "alarm":
		if req.Hour < 0 || req.Hour > 23 || req.Minute < 0 || req.Minute > 59 {
			return errResult(ErrInvalidArgument, "An alarm needs hour 0-23 and minute 0-59.")
		}
		for _, d := range req.Days {
			if d < 1 || d > 7 {
				return errResult(ErrInvalidArgument, "days are 1 (Monday) to 7 (Sunday).")
			}
		}
	case "timer":
		if req.Seconds < 1 || req.Seconds > 86400 {
			return errResult(ErrInvalidArgument, "A timer needs seconds from 1 to 86400.")
		}
	default:
		return errResult(ErrInvalidArgument, "kind is alarm or timer, not %q.", req.Kind)
	}
	return s.phoneTools(ctx, req.Call, true, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		got, err := pt.SetAlarm(ctx, driver.AlarmRequest{
			Kind: req.Kind, Hour: req.Hour, Minute: req.Minute, Days: req.Days,
			Label: strings.TrimSpace(req.Label), Seconds: req.Seconds,
		})
		if err != nil {
			return nil, err
		}
		return &Result{Status: StatusSettled, Message: alarmText(req, got)}, nil
	})
}

// alarmText is what phone_set_alarm returns: the alarm or timer as the clock
// app took it.
func alarmText(req AlarmRequest, got *driver.AlarmResult) string {
	if got == nil {
		got = &driver.AlarmResult{}
	}
	if req.Kind == "timer" {
		s := "Timer started for " + durationText(time.Duration(req.Seconds)*time.Second)
		if req.Label != "" {
			s += fmt.Sprintf(", labelled %q", req.Label)
		}
		return s + "."
	}
	s := fmt.Sprintf("Alarm set for %02d:%02d", req.Hour, req.Minute)
	if days := weekdaysText(req.Days); days != "" {
		s += ", every " + days
	}
	if req.Label != "" {
		s += fmt.Sprintf(", labelled %q", req.Label)
	}
	return s + ". The clock app may show it; open Clock to check if the next alarm does not ring."
}

// weekdaysText is "Monday", "Monday and Wednesday", "Monday, Wednesday and
// Friday", or "day" for every day.
func weekdaysText(days []int) string {
	if len(days) == 0 {
		return ""
	}
	names := make([]string, 0, len(days))
	for _, d := range days {
		if d >= 1 && d <= 7 {
			names = append(names, time.Weekday(d%7).String())
		}
	}
	if len(names) == 7 {
		return "day"
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// durationText is "25 minutes", "1 hour 5 minutes", "45 seconds".
func durationText(d time.Duration) string {
	secs := int(d.Seconds())
	h, m, s := secs/3600, secs%3600/60, secs%60
	var parts []string
	if h > 0 {
		parts = append(parts, fmt.Sprintf("%d hour%s", h, plural(h)))
	}
	if m > 0 {
		parts = append(parts, fmt.Sprintf("%d minute%s", m, plural(m)))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("%d second%s", s, plural(s)))
	}
	return strings.Join(parts, " ")
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// AddCalendarEvent implements phone_add_calendar_event.
func (s *Session) AddCalendarEvent(ctx context.Context, req CalendarRequest) *Result {
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		return errResult(ErrInvalidArgument, "An event needs a title.")
	}
	if req.StartMS <= 0 {
		return errResult(ErrInvalidArgument, "An event needs start_ms, in milliseconds since the epoch.")
	}
	if req.EndMS <= 0 {
		return errResult(ErrInvalidArgument, "An event needs end_ms, in milliseconds since the epoch.")
	}
	if req.EndMS < req.StartMS {
		return errResult(ErrInvalidArgument, "end_ms is before start_ms.")
	}
	return s.phoneTools(ctx, req.Call, true, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		got, err := pt.AddCalendarEvent(ctx, driver.CalendarEvent{
			Title: req.Title, StartMS: req.StartMS, EndMS: req.EndMS, AllDay: req.AllDay,
			Location: strings.TrimSpace(req.Location), Description: strings.TrimSpace(req.Description),
			CalendarID: req.CalendarID, ReminderMin: req.ReminderMin,
		})
		if err != nil {
			return nil, err
		}
		msg := fmt.Sprintf("Added %q to the calendar %q: %s to %s", req.Title, got.Calendar, got.Start, got.End)
		if req.ReminderMin >= 0 {
			msg += fmt.Sprintf(", with a reminder %s before", durationText(time.Duration(req.ReminderMin)*time.Minute))
		}
		if got.ID != 0 {
			msg += fmt.Sprintf(" (event %d)", got.ID)
		}
		return &Result{Status: StatusSettled, Message: msg + "."}, nil
	})
}

// SearchContacts implements phone_search_contacts.
func (s *Session) SearchContacts(ctx context.Context, req ContactsRequest) *Result {
	req.Query = strings.TrimSpace(req.Query)
	if req.Query == "" {
		return errResult(ErrInvalidArgument, "A search needs a query: a name, a nickname or a number.")
	}
	if req.Limit <= 0 {
		req.Limit = 10
	}
	return s.phoneTools(ctx, req.Call, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		found, err := pt.SearchContacts(ctx, driver.ContactQuery{Query: req.Query, Limit: req.Limit})
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if len(found) == 0 {
			fmt.Fprintf(&b, "No contact matches %q.", req.Query)
			return &Result{Status: StatusSettled, Message: b.String()}, nil
		}
		fmt.Fprintf(&b, "%d contact%s match %q:", len(found), plural(len(found)), req.Query)
		for _, c := range found {
			b.WriteString("\n" + c.Name)
			if len(c.Numbers) > 0 {
				b.WriteString(" · " + strings.Join(c.Numbers, ", "))
			}
			if len(c.Emails) > 0 {
				b.WriteString(" · " + strings.Join(c.Emails, ", "))
			}
		}
		return &Result{Status: StatusSettled, Message: b.String()}, nil
	})
}

// ReadMessages implements phone_read_sms.
func (s *Session) ReadMessages(ctx context.Context, req MessagesRequest) *Result {
	req.Address = strings.TrimSpace(req.Address)
	if req.Limit <= 0 {
		req.Limit = 20
	}
	return s.phoneTools(ctx, req.Call, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		msgs, err := pt.ReadMessages(ctx, driver.MessageQuery{Address: req.Address, SinceMS: req.SinceMS, Limit: req.Limit})
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if len(msgs) == 0 {
			b.WriteString("No text matches.")
			return &Result{Status: StatusSettled, Message: b.String()}, nil
		}
		fmt.Fprintf(&b, "%d text%s, newest first:", len(msgs), plural(len(msgs)))
		masked := 0
		for _, m := range msgs {
			dir := "from"
			if !m.Incoming {
				dir = "to"
			}
			line := fmt.Sprintf("\n[%s] %s %s: %s", m.Time, dir, m.Address, oneLine(m.Body))
			if m.OTPMasked {
				masked++
				line += " (one-time code hidden)"
			}
			b.WriteString(line)
		}
		if masked > 0 {
			fmt.Fprintf(&b, "\n%d of them held a one-time code, shown as ●●●●: the person enters it themselves.", masked)
		}
		return &Result{Status: StatusSettled, Message: b.String()}, nil
	})
}

// ReadNotifications implements phone_read_notifications.
func (s *Session) ReadNotifications(ctx context.Context, req NotificationsRequest) *Result {
	req.Package = strings.TrimSpace(req.Package)
	if req.Limit <= 0 {
		req.Limit = 20
	}
	return s.phoneTools(ctx, req.Call, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		list, err := pt.ReadNotifications(ctx, driver.NotificationQuery{Package: req.Package, SinceMS: req.SinceMS, Limit: req.Limit})
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if len(list) == 0 {
			b.WriteString("No notification matches. Pinky hears them only while notification access is on.")
			return &Result{Status: StatusSettled, Message: b.String()}, nil
		}
		fmt.Fprintf(&b, "%d notification%s, newest first:", len(list), plural(len(list)))
		for _, n := range list {
			app := n.App
			if app == "" {
				app = n.Package
			}
			text := n.Text
			if n.Title != "" {
				text = strings.TrimSpace(n.Title + ": " + n.Text)
			}
			line := fmt.Sprintf("\n[%s] %s: %s", n.Time, app, oneLine(text))
			if n.OTPMasked {
				line += " (one-time code hidden)"
			}
			b.WriteString(line)
		}
		return &Result{Status: StatusSettled, Message: b.String()}, nil
	})
}

// ReadCallLog implements phone_read_call_log.
func (s *Session) ReadCallLog(ctx context.Context, req CallLogRequest) *Result {
	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	switch req.Kind {
	case "", "incoming", "outgoing", "missed":
	default:
		return errResult(ErrInvalidArgument, "kind is incoming, outgoing or missed.")
	}
	if req.Limit <= 0 {
		req.Limit = 20
	}
	return s.phoneTools(ctx, req.Call, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		calls, err := pt.ReadCallLog(ctx, driver.CallLogQuery{Kind: req.Kind, SinceMS: req.SinceMS, Limit: req.Limit})
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if len(calls) == 0 {
			b.WriteString("No call matches.")
			return &Result{Status: StatusSettled, Message: b.String()}, nil
		}
		fmt.Fprintf(&b, "%d call%s, newest first:", len(calls), plural(len(calls)))
		for _, c := range calls {
			who := c.Number
			if c.Name != "" {
				who = c.Name + " (" + c.Number + ")"
			}
			line := fmt.Sprintf("\n[%s] %s %s", c.Time, c.Kind, who)
			if c.Seconds > 0 {
				line += fmt.Sprintf(", %s", durationText(time.Duration(c.Seconds)*time.Second))
			}
			b.WriteString(line)
		}
		return &Result{Status: StatusSettled, Message: b.String()}, nil
	})
}

// Location implements phone_location.
func (s *Session) Location(ctx context.Context, req Call) *Result {
	return s.phoneTools(ctx, req, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		at, err := pt.Location(ctx)
		if err != nil {
			return nil, err
		}
		return &Result{Status: StatusSettled, Message: fmt.Sprintf(
			"The phone is at %.5f, %.5f (accurate to about %d m), read %s.",
			at.Latitude, at.Longitude, int(at.AccuracyM+0.5), at.Time)}, nil
	})
}

// ReadCalendar implements phone_read_calendar.
func (s *Session) ReadCalendar(ctx context.Context, req CalendarReadRequest) *Result {
	if req.Limit <= 0 {
		req.Limit = 50
	}
	return s.phoneTools(ctx, req.Call, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		events, err := pt.ReadCalendar(ctx, driver.CalendarQuery{StartMS: req.StartMS, EndMS: req.EndMS, Limit: req.Limit})
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if len(events) == 0 {
			b.WriteString("No event in that span.")
			return &Result{Status: StatusSettled, Message: b.String()}, nil
		}
		fmt.Fprintf(&b, "%d event%s, by start:", len(events), plural(len(events)))
		for _, e := range events {
			line := fmt.Sprintf("\n%s - %s: %s", e.Start, e.End, e.Title)
			if e.AllDay {
				line += " (all day)"
			}
			if e.Location != "" {
				line += " at " + e.Location
			}
			if e.Calendar != "" {
				line += " (" + e.Calendar + ")"
			}
			b.WriteString(line)
		}
		return &Result{Status: StatusSettled, Message: b.String()}, nil
	})
}

// SendSMS implements phone_send_sms.
func (s *Session) SendSMS(ctx context.Context, req SendSMSRequest) *Result {
	req.To = strings.TrimSpace(req.To)
	if req.To == "" {
		return errResult(ErrInvalidArgument, "A text needs to: the number or the contact's number.")
	}
	if strings.TrimSpace(req.Body) == "" {
		return errResult(ErrInvalidArgument, "A text needs a body.")
	}
	return s.phoneTools(ctx, req.Call, true, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		sent, err := pt.SendSMS(ctx, driver.OutgoingText{To: req.To, Body: req.Body})
		if err != nil {
			return nil, err
		}
		msg := fmt.Sprintf("Sent a text to %s", sent.To)
		if sent.Parts > 1 {
			msg += fmt.Sprintf(" in %d parts", sent.Parts)
		}
		return &Result{Status: StatusSettled, Message: msg + "."}, nil
	})
}

// AppUsage implements phone_app_usage.
func (s *Session) AppUsage(ctx context.Context, req AppUsageRequest) *Result {
	if req.Limit <= 0 {
		req.Limit = 20
	}
	return s.phoneTools(ctx, req.Call, false, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		apps, err := pt.AppUsage(ctx, driver.UsageQuery{StartMS: req.StartMS, EndMS: req.EndMS, Limit: req.Limit})
		if err != nil {
			return nil, err
		}
		if len(apps) == 0 {
			return &Result{Status: StatusSettled, Message: "No app usage in that span."}, nil
		}
		var b strings.Builder
		b.WriteString("Time on screen, longest first:")
		for _, a := range apps {
			name := a.App
			if name == "" {
				name = a.Package
			}
			fmt.Fprintf(&b, "\n%s: %d min", name, a.Minutes)
		}
		return &Result{Status: StatusSettled, Message: b.String()}, nil
	})
}

// SystemControl implements phone_system_control: the volume, the ringer, the
// torch, the media controls, the clipboard, one of the settings panels, or
// the phone's state.
func (s *Session) SystemControl(ctx context.Context, req PhoneSystemRequest) *Result {
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	if req.Action == "" {
		req.Action = "volume"
	}
	changing := req.Action != "status" && req.Action != "clipboard_read"
	switch req.Action {
	case "volume":
		if req.Level != nil && (*req.Level < 0 || *req.Level > 100) {
			return errResult(ErrInvalidArgument, "level is 0 to 100.")
		}
	case "panel":
		if strings.TrimSpace(req.Panel) == "" {
			return errResult(ErrInvalidArgument, "A panel is volume, internet, wifi, nfc, quick_settings, notifications or settings.")
		}
	case "ringer":
		switch strings.ToLower(strings.TrimSpace(req.Ringer)) {
		case "", "sound", "normal", "vibrate", "silent", "mute":
		default:
			return errResult(ErrInvalidArgument, "mode is sound, vibrate or silent.")
		}
	case "media":
		switch strings.ToLower(strings.TrimSpace(req.Media)) {
		case "", "play_pause", "play", "pause", "toggle", "next", "previous", "prev", "stop":
		default:
			return errResult(ErrInvalidArgument, "media is play_pause, next, previous or stop.")
		}
	case "torch", "status", "clipboard_read", "clipboard_write":
	default:
		return errResult(ErrInvalidArgument, "action is volume, ringer, panel, torch, media, status, clipboard_read or clipboard_write.")
	}
	return s.phoneTools(ctx, req.Call, changing, func(ctx context.Context, pt driver.PhoneTools) (*Result, error) {
		got, err := pt.SystemControl(ctx, driver.SystemRequest{
			Action: req.Action, Stream: strings.ToLower(strings.TrimSpace(req.Stream)),
			Level: req.Level, Change: req.Change, Mute: req.Mute,
			Panel: strings.ToLower(strings.TrimSpace(req.Panel)),
			Ringer: strings.ToLower(strings.TrimSpace(req.Ringer)), On: req.On,
			Media: strings.ToLower(strings.TrimSpace(req.Media)), Text: req.Text,
		})
		if err != nil {
			return nil, err
		}
		return &Result{Status: StatusSettled, Message: systemText(req, got)}, nil
	})
}

// systemText is what phone_system_control returns for each action.
func systemText(req PhoneSystemRequest, got *driver.SystemResult) string {
	switch req.Action {
	case "panel":
		return fmt.Sprintf("Opened the %s panel.", strings.ReplaceAll(got.Panel, "_", " "))
	case "ringer":
		if req.Ringer == "" || strings.EqualFold(req.Ringer, got.Mode) {
			return fmt.Sprintf("The ringer is on %s.", got.Mode)
		}
		return fmt.Sprintf("The ringer is on %s, was %s.", got.Mode, req.Ringer)
	case "torch":
		if got.On {
			return "The torch is on."
		}
		return "The torch is off."
	case "media":
		if got.Playing {
			return fmt.Sprintf("Sent %s; music is playing.", strings.ReplaceAll(got.Media, "_", " "))
		}
		return fmt.Sprintf("Sent %s; nothing is playing now.", strings.ReplaceAll(got.Media, "_", " "))
	case "status":
		var parts []string
		parts = append(parts, fmt.Sprintf("battery %d%%%s", got.Battery, map[bool]string{true: ", charging", false: ""}[got.Charging]))
		parts = append(parts, fmt.Sprintf("network %s%s", got.Network, map[bool]string{true: " (online)", false: ""}[got.Online]))
		parts = append(parts, fmt.Sprintf("storage %d MB free of %d MB", got.FreeMB, got.TotalMB))
		parts = append(parts, fmt.Sprintf("screen %s", map[bool]string{true: "on", false: "off"}[got.ScreenOn]))
		parts = append(parts, fmt.Sprintf("locked %v", got.Locked))
		if len(got.Volumes) > 0 {
			var v []string
			for _, name := range []string{"media", "ring", "alarm", "notification", "call", "system"} {
				if level, ok := got.Volumes[name]; ok {
					v = append(v, fmt.Sprintf("%s %d%%", name, level))
				}
			}
			parts = append(parts, "volume "+strings.Join(v, ", "))
		}
		return strings.Join(parts, " \u00b7 ")
	case "clipboard_read":
		if got.Empty {
			return "The clipboard is empty."
		}
		return fmt.Sprintf("The clipboard holds %d characters:\n%s", got.Length, got.Text)
	case "clipboard_write":
		return fmt.Sprintf("Put %d characters on the clipboard.", got.Length)
	}
	stream := got.Stream
	if stream == "" {
		stream = "media"
	}
	return fmt.Sprintf("%s volume %d%% (step %d of %d; it was %d%%).",
		strings.ToUpper(stream[:1])+stream[1:], got.Level, got.Index, got.Max, got.Was)
}

// oneLine puts a message on one line, so that a result stays one line per
// entry.
func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}
