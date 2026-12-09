package fake

import (
	"context"
	"time"

	"github.com/DIYgod/pinky/internal/driver"
)

// The phone's own services (driver.PhoneTools), as a fake phone answers
// them: every call is recorded, and a test can say what the phone holds and
// what it answers with.

// PhoneCall is one call of the phone's own services, recorded in Calls.
type PhoneCall struct {
	Tool     string // set_alarm, add_calendar_event, search_contacts, read_sms, read_notifications, system, read_call_log, location, read_calendar, send_sms, app_usage
	Alarm    driver.AlarmRequest
	Event    driver.CalendarEvent
	Contact  driver.ContactQuery
	Message  driver.MessageQuery
	Notify   driver.NotificationQuery
	System   driver.SystemRequest
	CallLog  driver.CallLogQuery
	Calendar driver.CalendarQuery
	Text     driver.OutgoingText
	Usage    driver.UsageQuery
}

// Calls returns the phone-services calls this device took, in order.
func (d *Device) Calls() []PhoneCall {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]PhoneCall(nil), d.calls...)
}

// SetPhoneTools makes the phone's services answer with what f returns:
// contacts, texts and notifications, and the alarm, event or volume the
// phone saved. nil keeps the built-in ones. An error f returns is the
// phone's answer, so a test can hand back one wrapping
// driver.ErrNeedsPermission.
func (d *Device) SetPhoneTools(f func(c PhoneCall) (any, error)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.phoneTools = f
}

// SetPhoneToolsUnsupported makes the phone refuse the phone's services, as an
// iPhone or a phone without Pinky's app does.
func (d *Device) SetPhoneToolsUnsupported() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.noPhoneTools = true
}

// recordPhone records a call and returns what the test's f said.
func (d *Device) recordPhone(c PhoneCall) (any, error) {
	d.mu.Lock()
	f := d.phoneTools
	none := d.noPhoneTools
	d.calls = append(d.calls, c)
	d.mu.Unlock()
	if none {
		return nil, driver.ErrUnsupported
	}
	if f != nil {
		return f(c)
	}
	switch c.Tool {
	case "set_alarm":
		return &driver.AlarmResult{Kind: c.Alarm.Kind, Hour: c.Alarm.Hour, Minute: c.Alarm.Minute,
			Seconds: c.Alarm.Seconds, Label: c.Alarm.Label, Days: c.Alarm.Days}, nil
	case "add_calendar_event":
		return &driver.CalendarEventResult{ID: 41, Title: c.Event.Title, Calendar: "Personal", CalendarID: 1,
			StartMS: c.Event.StartMS, EndMS: c.Event.EndMS, AllDay: c.Event.AllDay,
			Start: time.UnixMilli(c.Event.StartMS).UTC().Format("2006-01-02 15:04"),
			End:   time.UnixMilli(c.Event.EndMS).UTC().Format("2006-01-02 15:04"), Location: c.Event.Location}, nil
	case "search_contacts":
		return []driver.Contact{{ID: 7, Name: "김민수", Numbers: []string{"010-1234-5678"}, Emails: []string{"minsoo@example.com"}}}, nil
	case "read_sms":
		return []driver.TextMessage{{Address: "010-1234-5678", Incoming: true, At: 1_765_000_000_000,
			Time: "2026-12-10 09:00", Body: "Pick up the parcel at 3.", OTPMasked: false}}, nil
	case "read_notifications":
		return []driver.PhoneNotification{{Package: "com.kakao.talk", App: "카카오톡", Title: "김민수",
			Text: "도착했어", At: 1_765_000_000_000, Time: "2026-12-10 09:00"}}, nil
	case "system":
		return &driver.SystemResult{Stream: "media", Level: 40, Index: 6, Max: 15, Was: 7, Panel: c.System.Panel,
			Mode: "sound", On: c.System.On, Media: c.System.Media, Playing: true, Text: c.System.Text,
			Battery: 64, Charging: true, Network: "wifi", Online: true, FreeMB: 47000, TotalMB: 128000,
			ScreenOn: true, Locked: false, Volumes: map[string]int{"media": 40, "ring": 70}}, nil
	case "read_call_log":
		return []driver.CallEntry{{Number: "010-1234-5678", Name: "김민수", Kind: "incoming", At: 1_765_000_000_000,
			Time: "2026-12-10 09:00", Seconds: 63}}, nil
	case "location":
		return &driver.PhoneLocation{Latitude: 37.5031, Longitude: 126.9561, AccuracyM: 12, Provider: "gps",
			At: 1_765_000_000_000, Time: "2026-12-10 09:00"}, nil
	case "read_calendar":
		return []driver.CalendarEntry{{Title: "치과", StartMS: 1_765_000_000_000, EndMS: 1_765_003_600_000,
			Start: "2026-12-10 09:00", End: "2026-12-10 10:00", Calendar: "Personal"}}, nil
	case "send_sms":
		return &driver.SentText{To: c.Text.To, Parts: 1, Sent: true}, nil
	case "app_usage":
		return []driver.AppUsage{{Package: "com.kakao.talk", App: "카카오톡", Minutes: 42}}, nil
	}
	return nil, driver.ErrUnsupported
}

// SetAlarm implements driver.PhoneTools.
func (d *Device) SetAlarm(_ context.Context, a driver.AlarmRequest) (*driver.AlarmResult, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "set_alarm", Alarm: a})
	if err != nil {
		return nil, err
	}
	if r, ok := out.(*driver.AlarmResult); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// AddCalendarEvent implements driver.PhoneTools.
func (d *Device) AddCalendarEvent(_ context.Context, e driver.CalendarEvent) (*driver.CalendarEventResult, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "add_calendar_event", Event: e})
	if err != nil {
		return nil, err
	}
	if r, ok := out.(*driver.CalendarEventResult); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// SearchContacts implements driver.PhoneTools.
func (d *Device) SearchContacts(_ context.Context, q driver.ContactQuery) ([]driver.Contact, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "search_contacts", Contact: q})
	if err != nil {
		return nil, err
	}
	if r, ok := out.([]driver.Contact); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// ReadMessages implements driver.PhoneTools.
func (d *Device) ReadMessages(_ context.Context, q driver.MessageQuery) ([]driver.TextMessage, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "read_sms", Message: q})
	if err != nil {
		return nil, err
	}
	if r, ok := out.([]driver.TextMessage); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// ReadNotifications implements driver.PhoneTools.
func (d *Device) ReadNotifications(_ context.Context, q driver.NotificationQuery) ([]driver.PhoneNotification, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "read_notifications", Notify: q})
	if err != nil {
		return nil, err
	}
	if r, ok := out.([]driver.PhoneNotification); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// SystemControl implements driver.PhoneTools.
func (d *Device) SystemControl(_ context.Context, s driver.SystemRequest) (*driver.SystemResult, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "system", System: s})
	if err != nil {
		return nil, err
	}
	if r, ok := out.(*driver.SystemResult); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// ReadCallLog implements driver.PhoneTools.
func (d *Device) ReadCallLog(_ context.Context, q driver.CallLogQuery) ([]driver.CallEntry, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "read_call_log", CallLog: q})
	if err != nil {
		return nil, err
	}
	if r, ok := out.([]driver.CallEntry); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// Location implements driver.PhoneTools.
func (d *Device) Location(_ context.Context) (*driver.PhoneLocation, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "location"})
	if err != nil {
		return nil, err
	}
	if r, ok := out.(*driver.PhoneLocation); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// ReadCalendar implements driver.PhoneTools.
func (d *Device) ReadCalendar(_ context.Context, q driver.CalendarQuery) ([]driver.CalendarEntry, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "read_calendar", Calendar: q})
	if err != nil {
		return nil, err
	}
	if r, ok := out.([]driver.CalendarEntry); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// SendSMS implements driver.PhoneTools.
func (d *Device) SendSMS(_ context.Context, m driver.OutgoingText) (*driver.SentText, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "send_sms", Text: m})
	if err != nil {
		return nil, err
	}
	if r, ok := out.(*driver.SentText); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}

// AppUsage implements driver.PhoneTools.
func (d *Device) AppUsage(_ context.Context, q driver.UsageQuery) ([]driver.AppUsage, error) {
	out, err := d.recordPhone(PhoneCall{Tool: "app_usage", Usage: q})
	if err != nil {
		return nil, err
	}
	if r, ok := out.([]driver.AppUsage); ok {
		return r, nil
	}
	return nil, driver.ErrUnsupported
}
