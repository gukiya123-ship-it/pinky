# This fork is unrestricted, on purpose

Pinky asks the person before steps that spend money or use a secret. This
fork — the one for this person's own phone and accounts — takes those gates
away, because the person asked for it: an agent can pay, transfer, type a
password and let Samsung Pass fill one in, and open the banking, wallet and
password apps, without an approval card and without being hidden from it.

## What is off

`internal/policy/defaults.yaml`, the bundled rules:

- `preset: 0` — no "When should agents ask you?" preset, so payments,
  transfers, sends, deletions, calls, installs, links and settings changes do
  not ask. The person can still choose preset 1 to 3 in Settings › Safety.
- The `Finance apps` and `Password managers` rules — banking, wallet and
  password-manager apps are not blocked, their screens are read like any
  other app's, and their notifications are not hidden.
- `phone_credentials: true` and `virtual_credentials: true` — typing into a
  password or one-time-code field goes through, on the phone and on a virtual
  phone. The phone's own passcode is still refused: that one is Pinky's, not a
  rule here.

The companion app on the phone has no gate of its own to lift: it types what
it is told, and the gateway above it decides. What it does keep is `own_ui`
(agents never touch Pinky's own buttons) and the mask on one-time codes in
texts and notifications (`Secrets.maskCodes`), which hides a code from an
agent's reading rather than blocking a step.

## What that means

- An agent's task can move money the person did not see, and can read and
  enter the secrets that open their accounts. That is what they asked this
  fork for; it is also theirs to keep an eye on. The task's history still
  records every step, and Stop still works.
- Anyone who can run code as this person's agent can do it. Keep the agents
  connected to this Pinky to ones trusted with the accounts.
- The repository is public: a build of Pinky's app signed with this fork's
  key is in its releases. A phone that installs one takes updates signed with
  that key, so treat the key as this fork's, not as Pinky's.

## Putting the gates back

Copy the values from upstream Pinky's `internal/policy/defaults.yaml`:
`preset: 2`, `phone_credentials: false`, `virtual_credentials: false`, and
the two `deny` rules for `finance` and `passwords`. A person can also do most
of it without a build: Settings › Safety sets the preset, blocks apps, and
turns on asking about sends, orders, deletions, calls, installs, links and
settings changes; and `docs/notes/native-tools.md` says which permissions the
native tools use.
