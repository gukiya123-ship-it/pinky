package android

import (
	"context"
	"errors"
	"fmt"

	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/driver/android/companion"
)

// The phone's own services without a tap on its screen (driver.PhoneTools):
// alarms and timers, the calendar, contacts, texts, notifications, and the
// volume and settings panels. The commands run in Pinky's app on the phone
// (NativeTools in android/companion, docs/notes/companion-protocol.md), so
// they need that app; without it the caller falls back to tapping the app.

// phoneTools returns the app's client for a phone-tools command.
func (d *Device) phoneTools(ctx context.Context) (*companion.Client, error) {
	c := d.companionClient(ctx)
	if c == nil {
		return nil, fmt.Errorf("%w: Pinky's app on %s does not answer, so this needs a tap on its screen",
			driver.ErrUnsupported, d.info.ID)
	}
	return c, nil
}

// phoneToolsErr maps the app's error codes onto the driver's errors, so that
// the gateway can tell a missing permission or an unknown app from a
// failure.
func phoneToolsErr(err error) error {
	var e *companion.Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case "permission_needed":
		return fmt.Errorf("%w: %s", driver.ErrNeedsPermission, e.Message)
	case "unsupported":
		return fmt.Errorf("%w: %s", driver.ErrUnsupported, e.Message)
	case "not_found":
		return fmt.Errorf("%w: %s", driver.ErrNotFound, e.Message)
	}
	return fmt.Errorf("the phone answered: %s", e.Message)
}

// SetAlarm implements driver.PhoneTools.
func (d *Device) SetAlarm(ctx context.Context, a driver.AlarmRequest) (*driver.AlarmResult, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{"kind": a.Kind}
	if a.Kind == "timer" {
		params["seconds"] = a.Seconds
	} else {
		params["hour"] = a.Hour
		params["minute"] = a.Minute
		if len(a.Days) > 0 {
			params["days"] = a.Days
		}
	}
	if a.Label != "" {
		params["label"] = a.Label
	}
	var out driver.AlarmResult
	if err := c.Call(ctx, "set_alarm", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return &out, nil
}

// AddCalendarEvent implements driver.PhoneTools.
func (d *Device) AddCalendarEvent(ctx context.Context, e driver.CalendarEvent) (*driver.CalendarEventResult, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{
		"title":    e.Title,
		"start_ms": e.StartMS,
		"end_ms":   e.EndMS,
		"all_day":  e.AllDay,
	}
	if e.Location != "" {
		params["location"] = e.Location
	}
	if e.Description != "" {
		params["description"] = e.Description
	}
	if e.CalendarID > 0 {
		params["calendar_id"] = e.CalendarID
	}
	if e.ReminderMin >= 0 {
		params["reminder_min"] = e.ReminderMin
	}
	var out driver.CalendarEventResult
	if err := c.Call(ctx, "add_calendar_event", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return &out, nil
}

// SearchContacts implements driver.PhoneTools.
func (d *Device) SearchContacts(ctx context.Context, q driver.ContactQuery) ([]driver.Contact, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{"query": q.Query}
	if q.Limit > 0 {
		params["limit"] = q.Limit
	}
	var out struct {
		Contacts []driver.Contact `json:"contacts"`
		Count    int              `json:"count"`
	}
	if err := c.Call(ctx, "search_contacts", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return out.Contacts, nil
}

// ReadMessages implements driver.PhoneTools.
func (d *Device) ReadMessages(ctx context.Context, q driver.MessageQuery) ([]driver.TextMessage, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if q.Address != "" {
		params["address"] = q.Address
	}
	if q.SinceMS > 0 {
		params["since_ms"] = q.SinceMS
	}
	if q.Limit > 0 {
		params["limit"] = q.Limit
	}
	var out struct {
		Messages []driver.TextMessage `json:"messages"`
		Count    int                  `json:"count"`
	}
	if err := c.Call(ctx, "read_sms", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return out.Messages, nil
}

// ReadNotifications implements driver.PhoneTools.
func (d *Device) ReadNotifications(ctx context.Context, q driver.NotificationQuery) ([]driver.PhoneNotification, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if q.Package != "" {
		params["package"] = q.Package
	}
	if q.SinceMS > 0 {
		params["since_ms"] = q.SinceMS
	}
	if q.Limit > 0 {
		params["limit"] = q.Limit
	}
	var out struct {
		Notifications []driver.PhoneNotification `json:"notifications"`
		Count         int                        `json:"count"`
	}
	if err := c.Call(ctx, "read_notifications", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return out.Notifications, nil
}

// SystemControl implements driver.PhoneTools.
func (d *Device) SystemControl(ctx context.Context, s driver.SystemRequest) (*driver.SystemResult, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{"action": s.Action}
	switch s.Action {
	case "panel":
		params["panel"] = s.Panel
	case "volume":
		if s.Stream != "" {
			params["stream"] = s.Stream
		}
		switch {
		case s.Level != nil:
			params["level"] = *s.Level
		case s.Change != 0:
			params["change"] = s.Change
		case s.Mute:
			params["mute"] = true
		}
	case "ringer":
		if s.Ringer != "" {
			params["mode"] = s.Ringer
		}
	case "torch":
		params["on"] = s.On
	case "media":
		params["media"] = s.Media
	case "clipboard_write":
		params["text"] = s.Text
	}
	var out driver.SystemResult
	if err := c.Call(ctx, "system", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return &out, nil
}

// ReadCallLog implements driver.PhoneTools.
func (d *Device) ReadCallLog(ctx context.Context, q driver.CallLogQuery) ([]driver.CallEntry, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if q.Kind != "" {
		params["type"] = q.Kind
	}
	if q.SinceMS > 0 {
		params["since_ms"] = q.SinceMS
	}
	if q.Limit > 0 {
		params["limit"] = q.Limit
	}
	var out struct {
		Calls []driver.CallEntry `json:"calls"`
		Count int                `json:"count"`
	}
	if err := c.Call(ctx, "read_call_log", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return out.Calls, nil
}

// Location implements driver.PhoneTools.
func (d *Device) Location(ctx context.Context) (*driver.PhoneLocation, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	var out driver.PhoneLocation
	if err := c.Call(ctx, "location", map[string]any{}, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return &out, nil
}

// ReadCalendar implements driver.PhoneTools.
func (d *Device) ReadCalendar(ctx context.Context, q driver.CalendarQuery) ([]driver.CalendarEntry, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if q.StartMS > 0 {
		params["start_ms"] = q.StartMS
	}
	if q.EndMS > 0 {
		params["end_ms"] = q.EndMS
	}
	if q.Limit > 0 {
		params["limit"] = q.Limit
	}
	var out struct {
		Events []driver.CalendarEntry `json:"events"`
		Count  int                    `json:"count"`
	}
	if err := c.Call(ctx, "read_calendar", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return out.Events, nil
}

// SendSMS implements driver.PhoneTools.
func (d *Device) SendSMS(ctx context.Context, m driver.OutgoingText) (*driver.SentText, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	var out driver.SentText
	if err := c.Call(ctx, "send_sms", map[string]any{"to": m.To, "body": m.Body}, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return &out, nil
}

// AppUsage implements driver.PhoneTools.
func (d *Device) AppUsage(ctx context.Context, q driver.UsageQuery) ([]driver.AppUsage, error) {
	c, err := d.phoneTools(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]any{}
	if q.StartMS > 0 {
		params["start_ms"] = q.StartMS
	}
	if q.EndMS > 0 {
		params["end_ms"] = q.EndMS
	}
	if q.Limit > 0 {
		params["limit"] = q.Limit
	}
	var out struct {
		Apps []driver.AppUsage `json:"apps"`
	}
	if err := c.Call(ctx, "app_usage", params, &out); err != nil {
		return nil, phoneToolsErr(err)
	}
	return out.Apps, nil
}
