# User journeys

## J1 — Set up a family (parent)
1. Operator runs `sackgeld-admin setup-link` and opens the link.
2. Parent enters family name and own display name, registers a passkey.
3. Parent stores the 10 recovery codes.
4. Parent adds a child (name, avatar) and optionally an opening balance.
5. Parent configures pocket money (e.g. CHF 10 every Friday).

## J2 — Onboard a child's phone
1. Parent opens the child's devices and generates a QR code (valid 15 minutes).
2. Child scans it, confirms "This is Lena's phone", registers a passkey (or receives a device key).
3. Child installs Sackgeld to the home screen following the guidance.

## J3 — Invite another parent
1. Parent creates an invitation link, selects which children the new parent may manage.
2. The invitee opens the link, enters a name, registers a passkey, stores recovery codes.

## J4 — Weekly pocket money
1. Friday 06:00 Europe/Zurich: the scheduler credits CHF 10 (attributed to the father); configured automatic
   savings move CHF 4 into the bike goal in the same transaction.
2. Lena sees a notification and the new balance; the dashboard shows the next payment.

## J5 — Cash and spending
1. Lena requests CHF 20 cash. Both parents see the request; the mother approves (funds reserved) and later
   hands over the cash and marks it executed (pocket → cash).
2. Lena buys a comic for CHF 5 and records it (amount + category, ~10 s).
3. Once a month Lena counts her Portemonnaie; a CHF 0.50 difference is booked as an adjustment with a reason.

## J6 — Saving for a goal
1. Lena turns a wish ("Gaming headset", CHF 120) into a goal and moves CHF 30 into it.
2. The calculator shows that saving CHF 5 per week takes about 17 weeks; she saves this as an automatic rule.
3. When the goal is reached she requests a goal purchase; the parent executes it.

## J7 — Parent purchase and correction
1. The father records a game bought online for CHF 25 from Lena's pocket money.
2. The shop refunds CHF 10; he records a partial refund linked to the purchase.
3. A mistyped deposit is corrected: reversal + corrected replacement, both visible in history.

## J8 — Insights and export
Lena reviews the month: spent CHF 15, saved CHF 30, biggest category "Books". A parent exports CSV and the
full JSON family data.

## J9 — Lost phone
A parent revokes Lena's device; the session ends immediately. A new QR code onboards the new phone.
