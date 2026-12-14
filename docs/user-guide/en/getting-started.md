# Sackgeld – Getting started

*Your money. Your goals. Your future.*

This guide describes the Sackgeld beta `0.1.0-beta.1`. Terms in **bold** are the exact labels shown in the
app when the language is set to English. Deutsche Version: [../de/erste-schritte.md](../de/erste-schritte.md).

## What is Sackgeld?

Sackgeld is an app in which a family records their children's pocket money. **Sackgeld is not a bank and never
moves real money. It records what your family agrees on.** When you hand over money, buy something or save, you
record it in Sackgeld – you move the real money yourself.

Every entry is stored in a journal that cannot be changed afterwards. Mistakes are corrected with a compensating
entry; the original entry stays visible.

## The three places for money

| Place | Meaning |
|---|---|
| **Pocket money account** (short: **Account**) | Money your parents manage for the child. Allowance is paid here. |
| **Wallet** | Cash the child holds. |
| **Savings** / **Savings goals** | Money set aside for a goal. It still belongs to the child. |

- **Total wealth** = pocket money account + wallet + savings.
- **Available** ("frei verfügbar") = pocket money account minus reserved amounts, plus wallet. Savings are not included.
- **Reserved** money is held back for an approved request (see "Requests").
- Moving money between these places (e.g. paying out cash or saving) is a **transfer**: total wealth stays the
  same, and it counts neither as income nor as expense.

Amounts are entered in CHF, e.g. `12.50`. With English selected, amounts are shown as CHF 1,234.50; with
Deutsch (Schweiz) as CHF 1’234.50.

## For parents

### 1. Set up your family (one-time setup link)

1. The person operating Sackgeld creates a setup link (`sackgeld-admin setup-link`, see
   [installation](../../operations/installation.md)). The link is valid for 24 hours and works once.
2. Open the link. On **Set up your family** enter **Family name**, **Your display name** and optionally
   **Device name**.
3. Tap **Create passkey and family**. Your device asks for fingerprint, face or device PIN. A passkey replaces
   passwords; it stays on your device or in your password manager.

Passkeys only work over HTTPS (or locally on `http://localhost`) and need JavaScript.

### 2. Save your recovery codes

Right after setup Sackgeld shows ten **Recovery codes**. They are shown only once. Print them or store them in a
password manager (**Copy codes**) and confirm with **I have saved the codes**. Each code works only once. Anyone
who knows a code can sign in as you.

**Settings › Security** shows how many codes are left. With fewer than three, Sackgeld reminds you.
**Create new codes** invalidates all old codes.

### 3. Add a child and connect a device

1. **Settings › Add child**: choose a **Display name** (a first name or nickname is enough) and a picture. If
   **All parents have access** is ticked, every parent sees the child.
2. **Connect a device** opens next. Tap **Create QR code**. The code is valid for 15 minutes and works once.
   Instead of the QR code you can copy the link and pass it on securely.
3. The child scans the code with their device and taps **Create passkey**.
4. If the device cannot use passkeys: **This device cannot use passkeys?** › **Connect without passkey**. A
   secret device key is then stored only in this browser. If the browser storage is cleared or the child signs
   out, a new QR code is needed.

Later you find this under **Children** › child › **Profile & devices** › **Connect a device**.

Children have no e-mail address, password or recovery codes. Sackgeld only asks for a display name and a picture.

### 4. Recurring pocket money

Open the child › **Allowance** › **New allowance rule**:

- **Name**, **Amount**, **How often?** (**Weekly**, **Every two weeks**, **Monthly**), **Weekday** or
  **Day of month**, **Starting**, optionally **Until**, **Paid by**.
- Allowance is credited to the pocket money account at 6 am on payday (time zone Europe/Zurich).
- If a month has fewer days, it is paid on the last day.
- Missed payments (e.g. because the server was down) are caught up, never duplicated.
- **Pause** / **Resume**: resuming after a pause does not pay for the paused period.
- Editing a rule: changes apply to future payments. Past payments stay unchanged.
- **End**: no further payments will be made.
- A child can have several rules, e.g. from different parents.

One-off amounts are recorded with **Add money**: **Deposit**, **Gift**, **Reward**, **Allowance (manual)** or
**Opening balance**, either to the **Pocket money account** or to the **Wallet (cash handed over)**. The
**Opening balance** is for money that existed before Sackgeld; it does not count as income.

### 5. Cash

- **Pay out cash**: you hand out cash from the pocket money account. Money moves from the pocket money account to
  the wallet; total wealth stays the same.
- **Cash returned**: cash goes back into the pocket money account.
- **Spent cash** / **Received cash**: expenses and income in cash. Usually the child records these.

### 6. Count wallet (reconciliation)

**Count wallet**: count the cash, enter the amount, **Compare**. The recorded amount is shown only after
counting so it does not influence the result.

- **It matches exactly!** – done.
- If there is a **Difference**, first check whether something was forgotten (**Record forgotten expense** /
  **Record forgotten income**) and count again.
- Otherwise enter a **Reason for the adjustment** and **Record difference as adjustment**. The
  **Wallet adjustment** is shown separately and not counted as an expense.

### 7. Purchases, refunds and corrections

- **Record purchase**: for purchases the parents paid on the child's behalf. **Paid from** the pocket money
  account or a savings goal. Optionally with category and a photo of the receipt.
- **Receipt**: JPEG or PNG. The image is re-encoded and location data is removed.
- **Refund**: in the entry › **Record refund** (at most the amount still open).
- **Correct or reverse**: in the entry. **Entries are never deleted.** A correction reverses the entry and records
  it again with the **Correct amount**; **Reverse** undoes it completely. Both require a **Reason** and remain
  visible in the **History**.

Only parents can correct and reverse. A child can record a refund for their own cash expenses.

### 8. Approve requests

Children can send requests: **Cash payout**, **Buy something** or **Buy with savings goal**. Open requests
appear under **Requests** (with a counter) and as a notification.

1. **Approve** or **Reject** (optionally with a note).
2. Approving **reserves** the amount. Reserved money cannot be used for anything else.
3. After handing over the cash or buying: enter the **Actual amount** and **Done – record now**. If the amount
   differs, first **Change approved amount**.
4. **Withdraw approval** releases the reservation.

Requests expire after 14 days; approving resets the period to 14 days. The reservation is then released
automatically.

### 9. Add a second parent

**Settings › Invite a parent**: select the children under **Access to**, then **Create invitation**. The
invitation is valid for 72 hours and only once. Treat the link like a key. The invited person opens it, sees
**Join the family**, creates a passkey and receives their own recovery codes.

**Who manages whom?** controls which parent sees and manages which child. Under **Members** you can
**Deactivate** people: all their devices are signed out, entries are kept. The last active parent cannot be
removed.

### 10. Other settings

- **Categories**: add your own categories or **Hide** them (past entries keep them).
- **Activity log**: recent security-relevant and financial actions (who, what, when, outcome).
- **Profile**: name, picture, **Language** (Deutsch (Schweiz) / English), **Appearance** (**Automatic**,
  **Light**, **Dark**).

## For children

Hi! In Sackgeld you can see how much money you have and what you are saving for.

- **Overview**: at the top you see your **Total wealth**. Below it your **Account** (the money your parents keep
  for you), your **Wallet** (your cash) and your **Savings**.
- **Spent cash**: did you pay for something with your cash? Write it down here.
- **Received cash**: did you get cash, e.g. from your grandparents? Write it down here. If it is a present,
  tick **It is a gift**.
- **Count wallet**: count your cash and type in the amount. Sackgeld tells you if it matches.
- **Savings**: here are your **Savings goals**. Make a **New goal** and use **Save** to move money from your
  account to it. **Release** moves money back to your account. Saved money still belongs to you.
- **Save automatically**: with every allowance, part of it goes to your goal by itself – a fixed amount or a
  percentage.
- **Savings calculator**: try out how fast you reach your goal. Nothing is recorded.
- **Wish list**: collect wishes. You can turn any wish into a savings goal.
- **Send request**: ask your parents to pay out cash or buy something for you. If they say yes, the money is put
  aside for you.
- **History**: everything that happened is listed here. Nothing is ever deleted.
- **Profile**: choose language and appearance and turn on push notifications.

Lost your device or got a new phone? Ask your parents for a new QR code.

## Notifications and push

The bell at the top shows **Notifications**, e.g. new requests, received allowance or a reached goal.
**Mark all read** marks everything as read.

Turn on **Push notifications** per device under **Profile › Push notifications › Enable**. Push notifications
never contain amounts or names, only a generic notice. On iPhone and iPad, Sackgeld must first be installed and
opened from the home screen. Notifications are never the source of truth for balances – what the app shows is
what counts.

## Insights

Children open **Insights** via **Profile › Insights**. On a child's overview, **More insights** leads there
whenever the **Good to know** box is shown. For a **period** (**This week**, **This month**, **Last month**,
**This year**, **All time** or **Custom period**) it shows **Income**, **Expenses**, **Saved**, expenses by
category, income by source and charts of wealth and spending. Transfers such as cash payouts or saving do not
count as income or expenses; wallet adjustments are shown separately.

## Export and family deletion

- **Export data** (under Profile or Settings): **Entries (CSV)** for spreadsheets; parents additionally get
  **Entries of {name} (CSV)** per child and **Whole family (JSON)** – complete, machine-readable, without security
  keys. Exports contain your children's financial data. Keep them safe.
- **Delete family** (parents only, under Settings): deletes all entries, savings goals, requests and rules, all
  members, devices and passkeys, and all receipts and pictures. You must type the family name to confirm.
  **This cannot be undone.** Export your data first. Note: the data remains in the operator's backups until those
  expire.

## Lost device / recovering access

- **A child's device is lost**: child › **Profile & devices** › **Remove** next to the device. It is signed out
  immediately. Then create a new QR code.
- **Your own device is lost and you have another one**: **Settings › Security** › **Remove** next to the lost
  device, then **Sign out everywhere else**.
- **No device left**: on the sign-in page choose **Lost your passkey? Sign in with a recovery code**. After
  signing in with a code, **Security** opens: **Add passkey on this device**, **Remove** the lost device and
  **Create new codes**.
- **No codes and no device left**: another parent of the family can deactivate you under **Members** and invite
  you again. Without another parent there is no other way back in this beta.
- **Another own device**: **Security › Connect another device** (QR code, valid 15 minutes) or
  **Add passkey on this device**.

## Privacy in brief

- Children only need a display name and a picture. No e-mail, phone number, birth date or address.
- No ads, no tracking, no external services. All files are served by your own server.
- Children see only their own data; parents only the children assigned to them.
- Push notifications are optional and contain no amounts or names. They are delivered through the browser
  vendor's push service.
- For links in the wish list, the server never fetches the page itself.
- Details: [privacy architecture](../../architecture/privacy.md).

## Without internet

Sackgeld needs an internet connection to show balances and save entries.

- If the connection drops, the open page stays visible, the banner
  **Offline – displayed data may be outdated, saving is not possible.** appears and save buttons are disabled.
- Opening a new page without a connection shows **No connection** with **Try again**.
- Nothing is stored or sent later in the background. Record the entry once you are back online.

## Install the app

**Install the app** (under Profile or Settings) explains the steps for iPhone/iPad (Safari: share icon ›
**Add to Home Screen**), Android (Chrome: ⋮ menu › **Install app**) and computers (Chrome or Edge: install icon in
the address bar).
