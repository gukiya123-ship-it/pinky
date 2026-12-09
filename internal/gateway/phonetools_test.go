package gateway

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/driver/fake"
)

// newPhoneToolsGateway is a gateway over a fake phone that answers the
// phone's own services (driver.PhoneTools), with one session connected to
// it and a task running.
func newPhoneToolsGateway(t *testing.T) (*Session, *fake.Device) {
	t.Helper()
	dev := fake.NewDevice("pixel", "Pixel 9")
	g, err := New(Options{
		Providers:   []driver.Provider{fake.NewProvider(dev)},
		Policy:      testPolicy(t),
		TrustNewAgents: true,
		ApprovalTimeout: 3 * time.Second, MaxBlock: 2 * time.Second, SettleMax: 200 * time.Millisecond,
		PollInterval: 5 * time.Millisecond, DiscoverEvery: 20 * time.Millisecond, NoScreenshots: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close() })
	s := g.OpenSession(agent)
	t.Cleanup(s.Close)
	if res := s.Connect(context.Background(), ConnectRequest{Task: "Set a reminder"}); res.IsError() || res.Status != StatusSettled {
		t.Fatalf("connect: %+v", res)
	}
	return s, dev
}

// phone_set_alarm sets an alarm, with the repeat days and the label, and
// says what the clock app took.
func TestSetAlarm(t *testing.T) {
	s, dev := newPhoneToolsGateway(t)
	res := s.SetAlarm(context.Background(), AlarmRequest{Kind: "alarm", Hour: 7, Minute: 30, Days: []int{1, 3, 5}, Label: "medicine"})
	mustStatus(t, res, StatusSettled)
	for _, want := range []string{"07:30", "Monday", "Wednesday", "Friday", "medicine"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("message %q lacks %q", res.Message, want)
		}
	}
	calls := dev.Calls()
	if len(calls) != 1 || calls[0].Tool != "set_alarm" || calls[0].Alarm.Hour != 7 || calls[0].Alarm.Minute != 30 {
		t.Fatalf("calls: %+v", calls)
	}
}

// A timer without the alarm's fields, and the arguments checked before the
// phone is touched.
func TestSetTimerAndBadArguments(t *testing.T) {
	s, dev := newPhoneToolsGateway(t)
	res := s.SetAlarm(context.Background(), AlarmRequest{Kind: "timer", Seconds: 1500})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "25 minutes") {
		t.Errorf("message: %s", res.Message)
	}
	before := len(dev.Calls())
	for _, req := range []AlarmRequest{
		{Kind: "alarm", Hour: 25, Minute: 0},
		{Kind: "alarm", Hour: 7, Minute: 61},
		{Kind: "alarm", Hour: 7, Minute: 0, Days: []int{8}},
		{Kind: "timer", Seconds: 0},
		{Kind: "snooze"},
	} {
		if res := s.SetAlarm(context.Background(), req); !res.IsError() {
			t.Errorf("%+v: %+v", req, res)
		}
	}
	if len(dev.Calls()) != before {
		t.Errorf("a refused call reached the phone: %+v", dev.Calls()[before:])
	}
}

// The calendar, contacts, texts, notifications and the call log come back as
// lines an agent reads.
func TestPhoneReads(t *testing.T) {
	s, _ := newPhoneToolsGateway(t)
	ctx := context.Background()

	res := s.AddCalendarEvent(ctx, CalendarRequest{Title: "치과", StartMS: 1_765_000_000_000, EndMS: 1_765_003_600_000, ReminderMin: 30})
	mustStatus(t, res, StatusSettled)
	for _, want := range []string{"치과", "Personal", "reminder 30 minutes before"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("event message %q lacks %q", res.Message, want)
		}
	}

	res = s.SearchContacts(ctx, ContactsRequest{Query: "민수"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "김민수") || !strings.Contains(res.Message, "010-1234-5678") {
		t.Errorf("contacts message: %s", res.Message)
	}

	res = s.ReadMessages(ctx, MessagesRequest{Limit: 5})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "Pick up the parcel") {
		t.Errorf("texts message: %s", res.Message)
	}

	res = s.ReadNotifications(ctx, NotificationsRequest{Package: "com.kakao.talk"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "카카오톡") {
		t.Errorf("notifications message: %s", res.Message)
	}

	res = s.ReadCallLog(ctx, CallLogRequest{Kind: "incoming"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "김민수") || !strings.Contains(res.Message, "incoming") {
		t.Errorf("call log message: %s", res.Message)
	}

	res = s.ReadCalendar(ctx, CalendarReadRequest{StartMS: 1, EndMS: 2})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "치과") {
		t.Errorf("calendar message: %s", res.Message)
	}

	res = s.Location(ctx, Call{})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "37.50310") || !strings.Contains(res.Message, "126.95610") {
		t.Errorf("location message: %s", res.Message)
	}

	res = s.AppUsage(ctx, AppUsageRequest{})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "카카오톡: 42 min") {
		t.Errorf("usage message: %s", res.Message)
	}
}

// The volume, the ringer, the torch, the media controls, the clipboard, a
// panel and the phone's state, through one tool.
func TestSystemControl(t *testing.T) {
	s, _ := newPhoneToolsGateway(t)
	ctx := context.Background()

	res := s.SystemControl(ctx, PhoneSystemRequest{Action: "volume", Stream: "media", Level: intp(40)})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "Media volume 40%") || !strings.Contains(res.Message, "it was 7%") {
		t.Errorf("volume message: %s", res.Message)
	}

	res = s.SystemControl(ctx, PhoneSystemRequest{Action: "ringer", Ringer: "vibrate"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "vibrate") {
		t.Errorf("ringer message: %s", res.Message)
	}

	res = s.SystemControl(ctx, PhoneSystemRequest{Action: "torch", On: true})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "torch is on") {
		t.Errorf("torch message: %s", res.Message)
	}

	res = s.SystemControl(ctx, PhoneSystemRequest{Action: "media", Media: "next"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "next") {
		t.Errorf("media message: %s", res.Message)
	}

	res = s.SystemControl(ctx, PhoneSystemRequest{Action: "status"})
	mustStatus(t, res, StatusSettled)
	for _, want := range []string{"battery 64%", "charging", "network wifi", "storage 47000 MB free"} {
		if !strings.Contains(res.Message, want) {
			t.Errorf("status message %q lacks %q", res.Message, want)
		}
	}

	res = s.SystemControl(ctx, PhoneSystemRequest{Action: "panel", Panel: "internet"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "internet panel") {
		t.Errorf("panel message: %s", res.Message)
	}

	res = s.SystemControl(ctx, PhoneSystemRequest{Action: "clipboard_write", Text: "hello"})
	mustStatus(t, res, StatusSettled)
	if !strings.Contains(res.Message, "5 characters") {
		t.Errorf("clipboard write message: %s", res.Message)
	}

	if res := s.SystemControl(ctx, PhoneSystemRequest{Action: "volume", Level: intp(101)}); !res.IsError() {
		t.Errorf("level 101: %+v", res)
	}
	if res := s.SystemControl(ctx, PhoneSystemRequest{Action: "explode"}); !res.IsError() {
		t.Errorf("unknown action: %+v", res)
	}
}

// A phone that cannot do it without a tap (an iPhone, or an Android phone
// without Pinky's app) says so, and names the app.
func TestPhoneToolsNeedTheApp(t *testing.T) {
	s, dev := newPhoneToolsGateway(t)
	dev.SetPhoneToolsUnsupported()
	res := s.SetAlarm(context.Background(), AlarmRequest{Kind: "alarm", Hour: 7, Minute: 0})
	if !res.IsError() || res.Error != ErrUnsupported {
		t.Fatalf("result: %+v", res)
	}
	if !strings.Contains(res.Message, "Pinky's app") {
		t.Errorf("message: %s", res.Message)
	}
}

// A permission only the person can grant comes back as unsupported with the
// command that grants it.
func TestPhoneToolsPermissionNeeded(t *testing.T) {
	s, dev := newPhoneToolsGateway(t)
	dev.SetPhoneTools(func(fake.PhoneCall) (any, error) {
		return nil, driver.ErrNeedsPermission
	})
	res := s.SearchContacts(context.Background(), ContactsRequest{Query: "민수"})
	if !res.IsError() || res.Error != ErrUnsupported {
		t.Fatalf("result: %+v", res)
	}
	if !strings.Contains(res.Message, "Nothing was done") {
		t.Errorf("message: %s", res.Message)
	}
}

func intp(n int) *int { return &n }
