# Native tools: the phone's own services, without a tap

This fork of Pinky adds a family of tools that reach the phone's own services
instead of tapping its screen: alarms and timers, the calendar, contacts,
texts, notifications, the call log, the location, app usage, the volume,
ringer, torch and media controls, the clipboard, and the settings panels.
They come from the same idea as OpenPhoneUse's and PocketAgent's device tools,
and they run in Pinky's app on an Android phone (`android/companion`,
`NativeTools.kt`), so the gateway, the leases, the person's rules and the task
history cover them like any other step.

## The commands, as the app serves them

The companion protocol (`companion-protocol.md`) carries them as commands
beside `tree`, `set_text` and `gesture`. All of them are listed in `ping`'s
`features`.

| Command | Does | Permission |
| --- | --- | --- |
| `set_alarm` | an alarm in the clock app (`kind: alarm`, hour, minute, days 1-7, label), or a timer (`kind: timer`, seconds) | none |
| `add_calendar_event` | writes one event into a calendar the person may write to | `WRITE_CALENDAR` |
| `read_calendar` | the events in a span, from every calendar | `READ_CALENDAR` |
| `search_contacts` | contacts by name, nickname or number, with numbers and addresses | `READ_CONTACTS` |
| `read_sms` | recent texts, with one-time codes masked | `READ_SMS` |
| `send_sms` | sends a text from the phone's SIM | `SEND_SMS` |
| `read_notifications` | the notifications the phone showed, kept in memory by `PinkyNotificationService` | notification access |
| `read_call_log` | recent calls, by kind | `READ_CALL_LOG` |
| `location` | the phone's last known place | `ACCESS_FINE_LOCATION` or coarse |
| `app_usage` | how long each app was on the screen | usage access (Settings) |
| `system` | `volume`, `ringer`, `torch`, `media`, `status`, `clipboard_read`, `clipboard_write`, `panel` | none, but `ringer` may need Do Not Disturb access |

`screenshot` takes `grid` too: a number is the step in screen pixels, `true`
picks a round one for the screen's size (`GridLines`), and every line carries
its own pixel value.

One-time codes: `Secrets.maskCodes` turns a 4 to 8 digit code in a text or a
notification that reads as a verification into `●●●●`, so an agent can tell a
bank's alert from a delivery without ever seeing the code. Amounts, dates and
phone numbers keep their digits.

## The permissions

Android gives a permission that only a screen can ask for to an app with no
screen only from the computer. Each command that lacks one answers
`permission_needed` with the exact line that grants it:

    adb shell pm grant app.pinky.companion android.permission.READ_SMS
    adb shell pm grant app.pinky.companion android.permission.READ_CONTACTS
    adb shell pm grant app.pinky.companion android.permission.READ_CALENDAR
    adb shell pm grant app.pinky.companion android.permission.WRITE_CALENDAR
    adb shell pm grant app.pinky.companion android.permission.READ_CALL_LOG
    adb shell pm grant app.pinky.companion android.permission.SEND_SMS
    adb shell pm grant app.pinky.companion android.permission.ACCESS_FINE_LOCATION
    adb shell cmd notification allow_listener app.pinky.companion/app.pinky.companion.PinkyNotificationService
    adb shell cmd notification allow_dnd app.pinky.companion

Usage access has no adb grant on every Android: allow it in
Settings › Special access › Usage access › Pinky. The development build
(`app.pinky.companion.dev`) takes the same lines with its own package.

## The MCP tools

`phone_set_alarm`, `phone_add_calendar_event`, `phone_read_calendar`,
`phone_search_contacts`, `phone_read_sms`, `phone_send_sms`,
`phone_read_notifications`, `phone_read_call_log`, `phone_location`,
`phone_app_usage` and `phone_system_control` (volume, ringer, torch, media,
status, clipboard, panels) call them through `driver.PhoneTools`
(`internal/driver/driver.go`), which the Android driver implements in
`internal/driver/android/phonetools.go`. `phone_observe` takes `grid` and
`grid_step` and draws the coordinate grid on the screenshot
(`internal/gateway/grid.go`).

A phone that cannot do this answers `unsupported` and says why: an iPhone, or
an Android phone whose Pinky app is not installed or not running. The agent
then taps the app instead, as before.

## The tools this fork loosens

This fork is for one person's own phone and accounts, and it ships the safety
gates of Pinky widened: see `docs/notes/unrestricted.md` for what that means
and how to put them back.
