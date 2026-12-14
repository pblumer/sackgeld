# Functional requirements

IDs: `FR-<AREA>-NNN`. Source: master prompt sections in brackets. Status of implementation and evidence is
tracked in `docs/planning/development-program.md`.

## Family and identity (FAM, IDN)
| ID | Requirement |
|---|---|
| FR-FAM-001 | Multiple independent families per installation. [4.1] |
| FR-FAM-002 | A family has a name, default language, time zone (Europe/Zurich) and currency (CHF). [4.1, 19] |
| FR-FAM-003 | Any number of parents/caregivers and children per family. [4.1] |
| FR-FAM-004 | Parents receive access to children only through explicit assignments; assignment can be granted and revoked. [4.1, 16] |
| FR-FAM-005 | The last active parent of a family or child cannot be removed or deactivated. [4.1] |
| FR-FAM-006 | Members can be deactivated; deactivation revokes sessions, devices and push subscriptions. [4.1] |
| FR-FAM-007 | Family settings: rename family, manage categories, members, devices. [4.1] |
| FR-FAM-008 | Explicit, confirmed deletion of all family data. [17.4] |
| FR-FAM-009 | Child profile: display name, optional avatar, language and theme preference; no email/phone/birth date/legal name. [4.2] |
| FR-IDN-001 | Controlled bootstrap: one-time setup link; public registration disabled by default. [15.2] |
| FR-IDN-002 | Parent sign-in with passkeys (WebAuthn). [15.1] |
| FR-IDN-003 | Parent recovery with one-time high-entropy recovery codes; audited. [15.4] |
| FR-IDN-004 | Parent invitations (single-use, expiring) with child selection. [15.2] |
| FR-IDN-005 | QR-code device onboarding for children and additional parent devices (single-use, 15 min, scoped). [15.3] |
| FR-IDN-006 | Device-key fallback where passkeys are unavailable; revocable. [15.3] |
| FR-IDN-007 | Device and session management; revoke devices/sessions; logout. [15.5] |
| FR-IDN-008 | Rate limiting for authentication endpoints. [15.5] |

## Ledger and accounts (LED, ACC)
| ID | Requirement |
|---|---|
| FR-ACC-001 | Each child has a pocket money account and a cash wallet; each savings goal a savings pot. [5.1] |
| FR-ACC-002 | Total wealth = pocket + cash + savings; freely available = unreserved pocket + cash. [5.2] |
| FR-LED-001 | Balanced double-entry transactions; integer minor units; CHF. [6] |
| FR-LED-002 | Transaction types: opening balance, allowance, manual allowance, deposit, gift, reward, cash payout, cash return, cash expense, cash income, purchase, refund, savings contribution, savings withdrawal, savings goal purchase, reversal, cash adjustment; each classified income/expense/transfer/adjustment. [6.2] |
| FR-LED-003 | Metadata: amount, currency, type, effective date, created at, description, category, actor, source, destination, notes, goal, request, original transaction, idempotency key. [6.3] |
| FR-LED-004 | Immutability; corrections only via reversal, corrected replacement, (partial) refund; visible history. [6.4] |
| FR-LED-005 | Child asset accounts never negative; reserved money not usable by other operations. [6.1] |
| FR-LED-006 | Idempotent commands; no duplicates through retries. [6.1] |
| FR-LED-007 | Administrative read-only ledger verification command. [6.5] |
| FR-LED-008 | Reference scenario (5.3) passes as automated test. [5.3] |

## Pocket money automation (ALW)
| ID | Requirement |
|---|---|
| FR-ALW-001 | Multiple rules per child with name, amount, owner, weekly/biweekly/monthly recurrence, start/end, weekday/day, time zone, paused state. [7.1] |
| FR-ALW-002 | Month-end rule: days beyond month length fall on the last day of the month. [7.1] |
| FR-ALW-003 | Durable scheduler independent of sessions; restart-safe; recovers missed occurrences; no duplicates; DST-correct. [7.3] |
| FR-ALW-004 | Failures recorded and observable; health reporting. [7.3] |
| FR-ALW-005 | Rule changes affect future occurrences only; version history; pause/resume/end. [7.4] |
| FR-ALW-006 | Next payment date and amount on the child dashboard. [7.4] |

## Cash and spending (CSH, SPD)
| ID | Requirement |
|---|---|
| FR-SPD-001 | Parents record purchases on behalf of a child with amount, description, category, date, funding source (pocket or goal), optional receipt. [8.1] |
| FR-SPD-002 | Parents record deposits, gifts, rewards, manual pocket money, opening balances. [6.2] |
| FR-SPD-003 | Refunds linked to expenses, partial allowed, never exceeding the original. [6.4] |
| FR-CSH-001 | Cash payout: pocket → cash, not an expense. [8.2] |
| FR-CSH-002 | Cash return: cash → pocket. [5.1] |
| FR-CSH-003 | Child records cash purchases with amount + description/category; date defaults to today; recent categories offered. [8.3] |
| FR-CSH-004 | Child records cash income/gifts; child-entered records are marked. [8.4] |
| FR-CSH-005 | "Portemonnaie zählen": compare counted vs recorded, show difference, confirmed adjustment with reason, shown separately. [8.5] |

## Savings (SAV)
| ID | Requirement |
|---|---|
| FR-SAV-001 | Goals with name, description, target, saved (derived), target date, icon, priority, state, auto rule. [9.1] |
| FR-SAV-002 | States active, paused, achieved, purchased, archived; reaching target never auto-purchases. [9.2] |
| FR-SAV-003 | Closing a goal with balance requires explicit release to pocket money. [9.2] |
| FR-SAV-004 | Manual contributions and withdrawals. [9.3] |
| FR-SAV-005 | Automatic fixed/percent contributions from recurring pocket money; deterministic priority; floor rounding; capped at target; never exceeding income; atomic with payment. [9.3] |
| FR-SAV-006 | Forecast: percent, remaining, weekly rate, estimated weeks/date; basis planned vs historical; no false precision. [9.4] |
| FR-SAV-007 | Savings calculator without side effects; optional explicit save as auto rule. [9.5] |
| FR-SAV-008 | Wish list (name, price, description, link, priority, icon) convertible into a goal; links never fetched. [9.6] |

## Requests (REQ)
| ID | Requirement |
|---|---|
| FR-REQ-001 | Child creates cash payout, purchase and goal purchase requests. [10.1] |
| FR-REQ-002 | States pending, approved, rejected, cancelled, executed, expired with validated transitions. [10.3] |
| FR-REQ-003 | Approval reserves funds; rejection/cancel/expiry release; execution consumes reservation and posts atomically with audit and notification. [10.3] |
| FR-REQ-004 | No duplicate approval or execution under concurrent parents. [10.3] |
| FR-REQ-005 | Different actual amount requires a new approval. [10.3] |

## Notifications (NOT)
| ID | Requirement |
|---|---|
| FR-NOT-001 | In-app inbox for request created/approved/rejected/executed, purchase recorded, payout, pocket money credited, goal reached. [10.4] |
| FR-NOT-002 | Optional Web Push without sensitive payload. [14.4] |

## Categories, history, analytics, export (CAT, HIS, ANA, EXP)
| ID | Requirement |
|---|---|
| FR-CAT-001 | 13 localized default categories; family categories can be created, renamed, archived. [11.1] |
| FR-HIS-001 | Searchable, filterable, paginated history (date range, account, type, category, actor, classification). [11.2] |
| FR-HIS-002 | Transaction detail with actor, related corrections/refunds, attachments. [11.2] |
| FR-ANA-001 | Income, expenses, net, savings development, expenses by category, income by source, balance history, savings ratio for week/month/previous month/year/custom/all. [11.3] |
| FR-ANA-002 | Transfers never income/expense; reconciliation shown separately; refunds and reversals net correctly. [11.3] |
| FR-ANA-003 | Neutral educational sentences. [11.4] |
| FR-EXP-001 | CSV transaction export and JSON family export. [17.4] |

## Attachments (ATT)
| ID | Requirement |
|---|---|
| FR-ATT-001 | Receipt upload via camera or file; preview; authorized access; removal. [18] |
| FR-ATT-002 | JPEG/PNG only, sniffed, re-encoded without metadata, size limit, private storage, no original filename. [18] |

## App (PWA, UI)
| ID | Requirement |
|---|---|
| FR-PWA-001 | Installable PWA with manifest, icons, service worker, offline fallback, install guidance. [14] |
| FR-UI-001 | Child navigation Overview/Transactions/Savings/Profile with primary actions. [12.3] |
| FR-UI-002 | Parent navigation Overview/Children/Transactions/Requests/Settings; child switching. [12.4] |
| FR-UI-003 | Light/dark/system theme; de-CH and en. [12.2, 19] |
| FR-DEMO-001 | Optional, explicitly enabled fictional demo data; impossible in production mode. [34] |
