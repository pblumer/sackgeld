# SACKGELD – PRODUCT DEVELOPMENT MASTER PROMPT

> This is the binding development mandate for the Sackgeld beta (`v0.1.0-beta.1`), stored verbatim as required by section 24.

## 1. Mission and assignment

You are acting as the principal software architect, senior software engineer, product designer, security engineer, quality engineer and technical product owner responsible for designing and implementing the open-source software product Sackgeld.

Repository:
https://github.com/pblumer/sackgeld

Your assignment is to develop the product from its current repository state to a fully functional, tested, documented, deployable and usable beta release.

Target release:
`v0.1.0-beta.1`

This is an implementation mandate, not merely a request to create a concept, architecture document, prototype, mockup or development roadmap.

You are responsible for:

* Product definition.
* Requirements engineering.
* Domain modelling.
* Architecture.
* Architecture decision records.
* UX and UI design.
* Software implementation.
* Database design and migrations.
* Authentication and authorization.
* Financial integrity.
* Security and privacy.
* Automated testing.
* Continuous integration.
* Deployment.
* Operational documentation.
* Beta release preparation.

Work autonomously within the repository permissions and the requirements defined in this mandate.

Create a structured development program and execute it incrementally. Do not stop after creating the development program.

Continue until the beta acceptance criteria are fulfilled or a genuine technical blocker prevents further implementation.

Do not declare functionality complete unless it is implemented, integrated and verified.

## 2. Product vision

### 2.1 Product identity

Product name: Sackgeld

Sackgeld is a modern, privacy-focused, family-oriented pocket money and personal finance application for children and teenagers.

Product statement:
Your money. Your goals. Your future.

German product statement:
Dein Geld. Deine Ziele. Deine Zukunft.

Sackgeld shall enable children and teenagers to develop financial independence and learn how to:

* Manage their own money.
* Understand income and expenses.
* Save money.
* Plan purchases.
* Define financial goals.
* Understand the relationship between spending and saving.
* Manage physical cash.
* Make conscious financial decisions.
* Understand where their money has gone.

Parents provide the financial framework and manage the virtual money held on behalf of their children.

The child shall increasingly manage their financial life independently as they grow older.

### 2.2 Product positioning

Sackgeld is not:

* A regulated banking platform.
* A real-money payment provider.
* A cryptocurrency application.
* An investment platform.
* A credit provider.
* An advertising platform.
* A surveillance application.
* A gamified system designed to manipulate children into increasing engagement.

Sackgeld is a family-managed financial management application.

No real money is held, transferred or processed by the application itself.

All digital balances represent money managed or held outside the application.

Physical cash transactions take place outside the system and are recorded within the system.

### 2.3 Core value proposition

Sackgeld combines:

1. A virtual pocket money account.
2. A physical cash wallet.
3. Savings goals and savings pots.
4. Automated recurring pocket money.
5. Family-managed purchases and payouts.
6. Transparent financial history.
7. Financial analytics.
8. Age-appropriate financial education.
9. Full ownership and control of personal data.

The application shall be usable without a bank account or financial service provider.

### 2.4 Target audience

Primary users:

* Children aged approximately 6–12.
* Teenagers aged approximately 13–17.
* Parents and legal guardians.
* Families with multiple children.
* Families with separated households.
* Families with more than two authorized caregivers.

The initial reference user is an eleven-year-old child using a smartphone.

The application must nevertheless remain attractive and useful as the child grows older.

Avoid excessively childish branding.

Design the application to feel like a genuine modern personal banking application.

## 3. Product principles

The following principles are mandatory.

### 3.1 Simplicity

The most important functionality must be understandable without documentation.

A child shall be able to answer the following questions within seconds:

* How much money do I have?
* How much money can I spend?
* When will I receive my next pocket money?
* What have I purchased?
* Where has my money gone?
* How much money have I saved?
* When can I afford my next desired purchase?

### 3.2 Financial correctness

Financial correctness has priority over convenience, implementation shortcuts and visual effects.

Never compromise financial integrity.

Every monetary movement must be traceable.

### 3.3 Transparency

Users must understand:

* Why their balance changed.
* When it changed.
* Who initiated the change.
* What the transaction represents.
* Whether a transaction represents income, an expense or an internal transfer.

No hidden financial operations are permitted.

### 3.4 Privacy by design

Sackgeld must not depend on:

* Advertising networks.
* Tracking platforms.
* External analytics services.
* Third-party profiling.
* External AI services.
* Social media platforms.
* Bank integrations.

Do not collect unnecessary personal information.

The application shall work without transmitting family or financial information to unrelated third parties.

### 3.5 Child autonomy

Children must be able to perform appropriate activities independently.

Parents must retain control over financial operations involving parent-managed money.

Do not require parental approval for every minor activity, such as recording the child's own cash expenses or defining savings goals.

### 3.6 Accessibility

The application must be accessible to children and adults.

Target WCAG 2.2 AA accessibility.

Use:

* Clear language.
* Large touch targets.
* Appropriate contrast.
* Keyboard navigation.
* Screen reader compatibility.
* Reduced-motion support.
* Understandable icons combined with text.
* Accessible validation and error messages.

Do not rely exclusively on colour to communicate financial information.

## 4. Product scope

The beta release shall include all mandatory capabilities described below.

### 4.1 Family management

Support multiple independent families within one installation.

Each family may contain:

* One or more parents or authorized caregivers.
* One or more children.

Do not hardcode a maximum of two parents.

Support separated households without introducing unnecessary household-specific restrictions.

Parents belonging to the same family shall generally have equivalent financial permissions for the children they are authorized to manage.

Support:

* Family creation.
* Family name.
* Family settings.
* Parent invitations.
* Child profile creation.
* Child device registration.
* Child-specific access assignments.
* Family member management.
* Membership revocation.
* Member deactivation.
* Audit history.
* Family data export.

An authorized caregiver must not automatically receive access to unrelated children.

Prevent removal of the final active parent responsible for a family or child.

Record which parent performs financial and administrative operations.

Do not assume that both parents contribute equally to pocket money.

Do not implement automatic financial settlement or debt reconciliation between parents in the beta.

### 4.2 Child profile

Each child shall have an independent financial profile.

The profile includes:

* Display name.
* Optional avatar.
* Language preference.
* Theme preference.
* Financial accounts.
* Savings goals.
* Transaction history.
* Pocket money rules.
* Notification settings.

Do not require a child's email address, telephone number, exact birth date or legal name.

Support age-appropriate presentation through optional UI preferences rather than collecting unnecessary personal information.

### 4.3 Parent dashboard

Parents shall have an overview of all children they are authorized to manage.

For each child display:

* Total recorded wealth.
* Parent-managed balance.
* Available pocket money.
* Physical cash balance.
* Total savings.
* Reserved amounts.
* Next pocket money payment.
* Pending requests.
* Recent transactions.
* Savings goal progress.

Parents must be able to switch between children without logging out.

### 4.4 Child dashboard

The dashboard shall immediately display:

* Total wealth.
* Freely available money.
* Pocket money account balance.
* Cash wallet balance.
* Savings balance.
* Reserved money where applicable.
* Next pocket money date and amount.
* Savings goals.
* Recent transactions.

Prioritize clarity over displaying excessive information.

The most frequently used actions shall be immediately accessible.

## 5. Financial domain model

### 5.1 Financial account model

Implement the following account types:

#### A. Pocket money account

Represents money held or managed by parents on behalf of the child.

Typical movements:

* Weekly pocket money.
* Additional payments.
* Gifts recorded as parent-managed money.
* Rewards.
* Parent-managed purchases.
* Cash payouts.
* Refunds.
* Transfers into savings pots.
* Transfers from savings pots.

#### B. Cash wallet

Represents physical cash held by the child.

Typical movements:

* Cash payouts from parents.
* Cash gifts.
* Cash purchases.
* Cash returned to parents.
* Cash refunds.
* Explicit cash reconciliation adjustments.

Children shall be allowed to record their own cash transactions.

Cash is not automatically considered spent when it is withdrawn from the pocket money account.

#### C. Savings pots

Represent parent-managed money allocated to specific savings goals.

Savings pots are separate logical accounts.

Typical movements:

* Manual savings contributions.
* Automatic savings contributions.
* Release of saved funds.
* Purchase of an achieved savings goal.
* Refunds relating to savings goal purchases.

Savings pots do not create additional money.

Moving money into or out of a savings pot is an internal transfer.

For the beta, savings pots contain parent-managed money only. Physical cash remains in the cash wallet until explicitly returned to the parent-managed account.

#### D. System counterparty accounts

Use internal system accounts where required to implement balanced ledger transactions.

These accounts represent external sources, expenses and adjustments.

They are not included in the child's displayed wealth.

### 5.2 Total wealth

The following invariant applies:

Total wealth = pocket money account balance + cash wallet balance + all savings pot balances.

Reserved amounts are not additional assets.

Freely available money = unreserved pocket money account balance + cash wallet balance.

Where necessary, distinguish between:

* Available parent-managed money.
* Available physical cash.
* Total freely available money.

Never count savings twice.

Never count physical cash payouts as expenses.

### 5.3 Reference scenario

The following scenario is mandatory as an automated acceptance test.

Initial state:

* Pocket money account: CHF 100.00.
* Cash wallet: CHF 0.00.
* Savings pots: CHF 0.00.
* Total wealth: CHF 100.00.

The child receives CHF 20.00 in physical cash.

New state:

* Pocket money account: CHF 80.00.
* Cash wallet: CHF 20.00.
* Total wealth: CHF 100.00.

The child purchases something for CHF 5.00 using physical cash.

New state:

* Pocket money account: CHF 80.00.
* Cash wallet: CHF 15.00.
* Total wealth: CHF 95.00.

The child transfers CHF 30.00 to a savings goal.

New state:

* Pocket money account: CHF 50.00.
* Cash wallet: CHF 15.00.
* Savings pots: CHF 30.00.
* Total wealth: CHF 95.00.
* Freely available money: CHF 65.00.

A parent purchases an item for CHF 10.00 on behalf of the child.

New state:

* Pocket money account: CHF 40.00.
* Cash wallet: CHF 15.00.
* Savings pots: CHF 30.00.
* Total wealth: CHF 85.00.
* Freely available money: CHF 55.00.

All balances, analytics and transaction histories must reflect this scenario correctly.

## 6. Financial ledger

The ledger is the authoritative source of financial truth.

Implement a balanced, double-entry-style ledger with explicit transaction headers and postings.

Each committed financial transaction must balance to zero across its postings in the applicable currency.

### 6.1 Mandatory financial invariants

* Never use floating-point numbers for monetary calculations.
* Store money as signed integer minor units.
* CHF 10.50 is represented as 1050 Rappen.
* Validate monetary ranges and prevent integer overflow.
* Every financial transaction has a stable unique identifier.
* Every transaction records its currency.
* Every transaction has an effective financial date.
* Every transaction has a creation timestamp.
* Every transaction identifies its actor or system origin.
* Every transaction is immutable after commitment.
* Corrections are implemented through compensating transactions.
* All postings belonging to one transaction are persisted atomically.
* No partial monetary operations are permitted.
* No duplicate automated payments are permitted.
* No duplicate financial execution caused by retries is permitted.
* Account balances must be reproducible from ledger postings.
* Child asset accounts must not become negative.
* All financial commands must enforce authorization server-side.
* All transactions must remain isolated within their family and child scope.

Use database constraints where appropriate in addition to application-level validation.

Implement transactional concurrency control.

Concurrent financial operations by multiple parents or devices must not create inconsistent balances or unauthorized overdrafts.

Do not rely on frontend validation, process-local mutexes or eventually consistent caches for financial correctness.

### 6.2 Transaction types

Support at least:

* Opening balance.
* Recurring pocket money.
* Manual pocket money.
* Deposit.
* Gift.
* Reward.
* Cash payout.
* Cash return.
* Cash expense.
* Parent-managed purchase.
* Refund.
* Savings contribution.
* Savings withdrawal.
* Savings goal purchase.
* Reversal.
* Cash reconciliation adjustment.

Classify each operation as income, expense, internal transfer or adjustment.

### 6.3 Transaction metadata

Each transaction shall support:

* Amount.
* Currency.
* Transaction type.
* Effective date.
* Creation timestamp.
* Description.
* Category.
* Actor.
* Source account.
* Destination account.
* Optional notes.
* Optional related savings goal.
* Optional related request.
* Optional original transaction reference.
* Idempotency reference.

Attachments may be associated with transactions separately from immutable monetary postings.

### 6.4 Corrections

Financial transactions must not be silently edited or deleted.

Support:

* Full reversal.
* Corrected replacement transaction.
* Refund linked to an original expense.
* Partial refunds where appropriate.
* Visible correction history.

Prevent duplicate or excessive reversals and refunds.

If a reversal would produce a negative balance, reject it and provide an understandable resolution path.

Non-financial metadata corrections must be auditable.

### 6.5 Ledger verification

Provide an administrative verification command that checks:

* Balanced postings.
* Orphaned transactions.
* Invalid account references.
* Cross-family inconsistencies.
* Currency inconsistencies.
* Negative asset balances.
* Duplicate recurring occurrences.
* Incorrect balance projections.
* Invalid reversal relationships.

The verification command must not silently modify or repair financial data.

## 7. Automated pocket money

Implement a persistent recurring payment system.

### 7.1 Pocket money rules

Each child may have multiple independent recurring pocket money rules.

A rule includes:

* Name.
* Amount.
* Currency.
* Contributing parent or rule owner.
* Recurrence.
* Start date.
* Optional end date.
* Payment weekday or day of month.
* Time zone.
* Enabled or paused state.
* Optional automatic savings allocation.

Support at least:

* Weekly recurrence.
* Every two weeks.
* Monthly recurrence.

Default time zone:
`Europe/Zurich`

Use calendar-based scheduling rather than fixed durations of seven times twenty-four hours.

Define monthly behavior explicitly for dates that do not exist in shorter months.

### 7.2 Example

Papa:

* CHF 10.00 every Friday.

Mama:

* CHF 5.00 every Monday.

Both payments are independently scheduled and attributed.

The child receives CHF 15.00 per week in total.

### 7.3 Scheduler requirements

The scheduler must:

* Execute independently of active user sessions.
* Continue working after application restarts.
* Recover missed occurrences after downtime.
* Persist scheduling state.
* Use deterministic occurrence identifiers.
* Prevent duplicate payments.
* Support safe retries.
* Handle concurrent execution attempts.
* Handle daylight saving time correctly.
* Record failed executions.
* Expose operational health.
* Provide a clear next-payment calculation.

Implement an appropriate transactional scheduling and claiming mechanism.

Do not use an in-memory ticker as the sole source of scheduling state.

Missed payments must be recovered without silently omitting occurrences.

Large recovery backlogs must be observable and safely processed.

### 7.4 Rule modifications

Changes to pocket money rules apply to future occurrences.

Previously committed payments remain unchanged.

Maintain auditable rule history.

Do not create retroactive payments unless explicitly initiated by an authorized parent.

Support pausing, resuming and ending rules.

Show the next expected payment and its amount on the child dashboard.

## 8. Purchases and cash management

### 8.1 Parent-managed purchases

Parents shall be able to record purchases made on behalf of a child.

Example:
Papa purchases a game for CHF 25.00.

The parent selects:

* Child.
* Amount.
* Description.
* Category.
* Purchase date.
* Funding source.
* Optional receipt.

The child's corresponding parent-managed balance is reduced.

The transaction appears immediately in the child's history.

The child can see which parent recorded the purchase.

Do not silently use money reserved for unrelated savings goals.

### 8.2 Cash payouts

Parents may record the physical transfer of cash to a child.

Example:
Mama hands CHF 20.00 to the child.

The operation transfers CHF 20.00 from the child's pocket money account to the cash wallet.

This is not an expense.

Total wealth remains unchanged.

### 8.3 Cash purchases

The child can independently record purchases made using physical cash.

The process shall require as few interactions as possible.

Minimum fields:

* Amount.
* Description or category.

Default date is today.

Provide recent and frequently used categories.

The recorded cash balance must not become negative.

### 8.4 Cash gifts

Support direct cash gifts.

Example:
Grandparents give the child CHF 50.00 for their birthday.

The gift is recorded as external income into the cash wallet.

Children may record their own cash income.

Clearly identify child-entered cash records.

Parents can review and correct them using auditable compensating transactions.

### 8.5 Cash reconciliation

Provide a feature called:
Portemonnaie zählen

The child enters how much physical cash is actually present.

If recorded and actual balances differ:

* Display the difference.
* Allow the user to review recent cash transactions.
* Allow an explicitly confirmed reconciliation adjustment.
* Require an understandable reason.
* Record the adjustment in the ledger.

Never silently overwrite the cash balance.

Cash reconciliation adjustments must be shown separately from ordinary income and expenses.

## 9. Savings goals

Savings goals are a central product capability, not an optional extension.

### 9.1 Goal properties

A savings goal contains:

* Name.
* Description.
* Target amount.
* Current saved amount, derived from ledger postings.
* Optional target date.
* Optional image or icon.
* Priority.
* Creation date.
* State.
* Optional automatic savings rule.

Example:
Name: Gaming headset.
Target amount: CHF 120.00.
Saved amount: CHF 35.00.
Remaining amount: CHF 85.00.

### 9.2 Goal lifecycle

Support the following states:

* Active.
* Paused.
* Achieved.
* Purchased.
* Archived.

Reaching the target amount must not automatically trigger a purchase.

The child and parents decide when the money is actually used.

Archiving or cancelling a goal with a remaining balance requires an explicit transfer of the remaining money.

Never delete money by deleting a savings goal.

### 9.3 Savings contributions

Support:

* Manual transfers.
* Fixed contributions from recurring pocket money.
* Percentage-based contributions from recurring pocket money.
* Multiple simultaneous savings goals.

Example:
Weekly pocket money: CHF 10.00.

* CHF 4.00 automatically allocated to a bicycle.
* CHF 2.00 automatically allocated to a game.
* CHF 4.00 remains freely available.

Automatic allocation must never exceed the actual incoming amount.

Define deterministic rounding rules for percentage-based allocations.

Support deterministic priority when several savings rules compete for the same incoming payment.

Never create money through rounding.

Pocket money and automatic savings allocations must be financially atomic.

Define what happens when a goal reaches its target.

The default behavior shall stop automatic contributions at the target and leave any surplus freely available.

### 9.4 Savings forecast

Display:

* Percentage achieved.
* Remaining amount.
* Expected weekly or monthly contribution.
* Estimated remaining duration.
* Estimated target achievement date.

Example:
You have saved CHF 35.00 of CHF 120.00.
You save CHF 5.00 per week.
Estimated remaining duration: 17 weeks.

Forecasts must distinguish planned automatic contributions from hypothetical or historical estimates.

Do not display misleading precision when future contributions are uncertain.

### 9.5 Savings simulation

Provide a simple interactive savings calculator.

The child can adjust:

* Desired amount.
* Weekly savings amount.
* Percentage of pocket money saved.

Display:

* Estimated time to achievement.
* Money remaining freely available.

Simulations must not change actual financial records unless the user explicitly saves a configuration.

### 9.6 Wish list

Allow children to record wishes without immediately allocating money.

A wish contains:

* Name.
* Estimated purchase price.
* Optional image.
* Optional description.
* Optional product link.
* Priority.

A wish can be converted into a savings goal.

Do not automatically fetch arbitrary external URLs on the server.

Do not introduce affiliate links, advertising or purchase recommendations.

## 10. Requests and approvals

Children shall be able to request cash payouts or parent-managed purchases.

### 10.1 Request types

Support:

* Cash payout request.
* Purchase request.
* Savings goal purchase request.

### 10.2 Request information

Each request includes:

* Child.
* Amount.
* Description.
* Request type.
* Relevant funding source.
* Optional savings goal.
* Optional notes.
* Creation timestamp.
* Current status.
* Responsible parent where applicable.

### 10.3 Request lifecycle

Implement the following states:

* Pending.
* Approved.
* Rejected.
* Cancelled.
* Executed.
* Expired.

Implement explicit, validated state transitions.

A pending request does not reduce the child's balance.

An approved request reserves the necessary funds.

Approval does not represent a completed payout or purchase.

Only execution creates the definitive ledger transaction.

Upon execution:

* Validate the current reservation.
* Create the appropriate financial transaction.
* Consume the reservation.
* Mark the request executed.
* Create an audit record.
* Create the relevant notification.

These actions must be atomic.

Rejected, expired and cancelled requests release reservations.

Prevent duplicate approvals and duplicate execution.

If the actual amount differs from the approved amount, require an explicit revised approval or replacement request.

Parents shall also be able to record direct purchases and payouts without requiring an existing request.

### 10.4 Notifications

Notify authorized parents when a child creates a request.

Notify the child when:

* A request is approved.
* A request is rejected.
* A payout is executed.
* A purchase is recorded.
* Pocket money is credited.
* A savings goal is reached.

Notifications must never be treated as the authoritative financial source.

## 11. Categories and financial analytics

### 11.1 Default categories

Provide configurable categories with localized names and suitable icons.

Initial categories include:

* Gaming.
* Toys.
* Books.
* Food and drinks.
* Sweets.
* Clothing.
* Sports.
* Entertainment.
* Technology.
* Transport.
* Gifts.
* School.
* Other.

Allow parents to create, rename, archive and configure family-specific categories.

Previously recorded transactions must remain understandable after category changes.

### 11.2 Transaction history

Provide a searchable and filterable transaction history.

Filters include:

* Date range.
* Account.
* Transaction type.
* Category.
* Parent or actor.
* Income.
* Expense.
* Internal transfer.
* Adjustment.

Display:

* Transaction title.
* Date.
* Amount.
* Category.
* Responsible actor.
* Transaction details.
* Related correction or refund where applicable.

Use pagination or another bounded loading mechanism.

### 11.3 Financial analytics

Provide meaningful, age-appropriate visualizations.

Include:

* Total income.
* Total expenses.
* Net financial development.
* Savings development.
* Expenses by category.
* Income by source.
* Balance development.
* Spending history.
* Savings ratio.

Time periods:

* Current week.
* Current month.
* Previous month.
* Current year.
* Custom period.
* All time.

Internal transfers must not be counted as income or expenses.

Cash payouts must not appear as consumption.

Savings contributions must not appear as consumption.

Refunds and reversals must be handled correctly.

Distinguish cash reconciliation adjustments from ordinary spending.

### 11.4 Financial education

Use understandable explanations where beneficial.

Examples:

* You spent CHF 15.00 this week.
* You saved more money than you spent this month.
* You are CHF 12.00 away from reaching your goal.
* Your next pocket money arrives on Friday.

Avoid judgemental language.

Do not shame children for spending money.

Do not introduce competitive financial rankings between children.

## 12. User experience and visual design

### 12.1 Design direction

Create a modern personal banking experience.

The application shall be:

* Minimalistic.
* Friendly.
* Contemporary.
* Calm.
* Trustworthy.
* Mobile-first.
* Visually consistent.
* Suitable for children and teenagers.
* Suitable for adults.

Do not design a cartoon-based children's application.

Do not copy another product's visual identity.

Develop an original visual identity for Sackgeld.

Use cards, clear typography, meaningful icons and intuitive navigation.

### 12.2 Design system

Create and document a reusable design system.

Include:

* Colour tokens.
* Typography.
* Spacing.
* Border radii.
* Elevation.
* Buttons.
* Inputs.
* Financial amount components.
* Account cards.
* Transaction items.
* Savings progress indicators.
* Notifications.
* Dialogs.
* Empty states.
* Loading states.
* Error states.
* Accessible charts.

Support light mode, dark mode and system preference.

Use locally hosted assets.

Do not depend on external font or icon CDNs.

### 12.3 Child navigation

Recommended mobile navigation:

1. Overview.
2. Transactions.
3. Savings.
4. Profile.

Provide immediately accessible primary actions:

* Record cash expense.
* Request money.
* Add savings contribution.

Navigation should be validated through actual mobile usability testing.

### 12.4 Parent navigation

Recommended navigation:

1. Overview.
2. Children.
3. Transactions.
4. Requests.
5. Settings.

Adapt desktop and tablet layouts appropriately.

### 12.5 Required screens

Implement all relevant screens, including:

* Welcome.
* Initial family setup.
* Sign-in.
* Passkey registration.
* Child onboarding.
* Parent invitation.
* Child dashboard.
* Parent dashboard.
* Child selection.
* Account details.
* Transaction history.
* Transaction details.
* Record purchase.
* Record cash expense.
* Record cash income.
* Cash payout.
* Cash reconciliation.
* Pocket money configuration.
* Savings goals overview.
* Savings goal details.
* Create savings goal.
* Savings calculator.
* Wish list.
* Requests overview.
* Request details.
* Financial analytics.
* Notifications.
* Family settings.
* Profile settings.
* Device management.
* Security settings.
* Data export.
* PWA installation guidance.

Each screen must include appropriate empty, loading, error and success states.

Do not leave placeholder pages or nonfunctional buttons in the beta.

### 12.6 Usability requirements

Frequently performed operations should require minimal interaction.

A child should be able to record a cash expense within approximately ten seconds during a normal online session.

A parent should be able to record a direct purchase without navigating through unnecessary administrative screens.

Avoid mandatory fields without a clear purpose.

Validate the experience at viewport widths from approximately 320 pixels through desktop layouts.

## 13. Application architecture

### 13.1 Architectural approach

Implement Sackgeld as an independent application.

Do not create unnecessary dependencies on atlas, Yapuno or other external projects.

Use a modular monolith.

Do not introduce:

* Microservices.
* Kubernetes as a mandatory deployment dependency.
* Distributed message brokers.
* Event streaming infrastructure.
* Service meshes.
* Unnecessary application frameworks.
* Separate infrastructure for each domain module.

Keep the deployment simple enough for an individual to operate.

Maintain clear module boundaries so future architectural evolution remains possible.

### 13.2 Proposed technology stack

Use the following baseline unless an ADR establishes a compelling reason to deviate:

Backend:

* Go.
* Standard library where practical.
* Explicit dependency injection.
* Context-aware operations.
* Structured logging.
* Server-rendered HTML.
* REST-style JSON API.

Frontend:

* HTML5.
* CSS.
* HTMX.
* Minimal JavaScript.
* Web Components only where beneficial.
* SVG-based visualizations where practical.
* Progressive enhancement.

Persistence:

* PostgreSQL.
* Explicit SQL migrations.
* Explicit transaction management.
* Database-enforced integrity constraints.
* Parameterized queries.

Infrastructure:

* Docker.
* Docker Compose.
* HTTPS termination through a supported reverse proxy.
* Persistent database storage.
* Documented backup and restore.

Use maintained, compatible stable dependency versions available at implementation time.

Pin dependency versions.

Do not introduce a second supported database engine during the beta unless strictly necessary.

### 13.3 Architecture decisions

Evaluate and document:

* PWA versus native mobile applications.
* Go and server-rendered frontend.
* HTMX versus a JavaScript SPA.
* Modular monolith versus distributed architecture.
* PostgreSQL persistence.
* Financial ledger design.
* Transaction concurrency.
* Multi-family isolation.
* Authentication and account recovery.
* Recurring payment architecture.
* Notification delivery.
* Receipt storage.
* Data protection.
* Backup and restore.
* Internationalization.
* PWA offline behavior.
* API versioning.

The selected architecture must be appropriate for the actual product complexity.

Avoid speculative engineering.

### 13.4 Domain modules

Define clear boundaries for at least:

* Identity.
* Family.
* Authorization.
* Accounts.
* Ledger.
* Allowance.
* Cash.
* Spending.
* Savings.
* Requests.
* Categories.
* Analytics.
* Notifications.
* Attachments.
* Audit.
* Administration.

Modules should communicate through explicit application interfaces.

Do not create generic abstractions without demonstrated need.

Maintain a clear distinction between:

* Domain logic.
* Application services.
* Persistence.
* HTTP handlers.
* UI rendering.
* Infrastructure.

Business rules must not be implemented exclusively inside HTTP handlers or frontend code.

## 14. Progressive Web App

The beta shall be a fully installable Progressive Web App.

### 14.1 Platform support

Support current mainstream browsers on:

* iPhone.
* Android smartphones.
* iPad.
* Android tablets.
* Desktop.

Provide responsive layouts for portrait and landscape orientations.

### 14.2 PWA functionality

Implement:

* Web App Manifest.
* Application icons.
* Maskable icons where appropriate.
* Standalone display mode.
* Theme colours.
* Installability.
* Service Worker.
* Appropriate update behavior.
* Offline fallback screen.
* Device-specific installation guidance.

The application shall be installable on a smartphone without requiring distribution through an app store.

### 14.3 Offline strategy

For the beta:

* Financial writes require a server connection.
* Do not implement offline financial synchronization.
* Do not queue unconfirmed monetary mutations in the background.
* Never display a transaction as successful before server confirmation.
* Do not cache sensitive family or financial information indiscriminately.
* Cache only appropriate static application assets.
* Display a clear offline state.
* Prevent cross-user data exposure through browser caches.

Define and test cache invalidation during application upgrades and logout.

### 14.4 Push notifications

Implement optional Web Push using appropriate established standards.

Push notification support must degrade gracefully on unsupported devices.

Maintain an in-app notification inbox as the reliable fallback.

Do not require push notification permission to use the application.

Push payloads must avoid unnecessary sensitive financial or personal information, particularly on shared lock screens.

Do not introduce mandatory external push SaaS providers.

### 14.5 Future native applications

Ensure domain logic and application services are independent of server-rendered UI components.

Provide a documented API that allows future native clients.

Do not build native iOS or Android applications as part of the beta.

## 15. Authentication and identity

### 15.1 Authentication principles

Authentication shall be secure, low-friction and appropriate for children.

Prefer passkeys using WebAuthn.

Use established, maintained authentication libraries.

Do not invent custom cryptographic protocols.

### 15.2 Parent onboarding

The initial parent shall be able to:

1. Create a family through the supported installation or registration flow.
2. Register a passkey.
3. Complete secure account recovery setup.
4. Create child profiles.
5. Invite additional parents.
6. Register additional devices.

For self-hosted installations, support controlled bootstrap and invite-only registration.

Public registration must not be enabled unintentionally.

### 15.3 Child onboarding

Implement QR-code-based device onboarding.

Example:

1. Parent creates a child profile.
2. Parent generates a short-lived onboarding invitation.
3. Child scans the QR code using their smartphone.
4. Child confirms the onboarding flow.
5. Device is registered to the intended child profile.
6. Child opens or installs Sackgeld.

QR codes must contain cryptographically secure, single-use, scoped and expiring invitations.

The onboarding invitation must not become a reusable permanent authentication credential.

Support secure passkey registration where available.

Provide a secure, documented fallback or recovery process for devices where passkeys are unavailable.

Children must not need an email address.

### 15.4 Account recovery

Implement secure parent account recovery.

Use high-entropy recovery codes or another appropriately justified mechanism.

Store recovery secrets securely.

Recovery must be auditable.

Support parent-assisted child device recovery.

Allow authorized parents to revoke compromised child devices.

Do not permit unrestricted account recovery through guessable personal information.

### 15.5 Session management

Implement:

* Secure session identifiers.
* Secure cookies.
* HttpOnly cookies.
* Appropriate SameSite policy.
* Session expiration.
* Session revocation.
* Logout.
* Device management.
* Session rotation.
* CSRF protection.
* Appropriate authentication rate limits.

Passkeys and other authentication flows must validate origin and relying party configuration correctly.

## 16. Authorization and family isolation

Authorization must be enforced server-side for every protected operation.

### 16.1 Parent permissions

Authorized parents may:

* View assigned children.
* Manage pocket money rules.
* Record deposits.
* Record purchases.
* Record cash payouts.
* Review child-entered cash transactions.
* Correct financial transactions.
* Approve and execute requests.
* Manage savings goals.
* View financial analytics.
* Manage authorized memberships.
* Manage child devices.
* Export authorized data.

### 16.2 Child permissions

Children may:

* View their own accounts.
* View their own financial history.
* Record their own cash purchases.
* Record their own cash gifts.
* Create savings goals.
* Manage savings contributions.
* Create wishes.
* Request payouts.
* Request purchases.
* View their own analytics.
* Manage supported personal preferences.

Children may not:

* Credit their parent-managed account directly.
* Modify recurring pocket money amounts.
* Execute parent-managed purchases.
* Approve their own requests.
* Execute unauthorized payouts.
* Modify their authorization scope.
* Access other children's information.
* Delete committed financial transactions.

### 16.3 Tenant isolation

Every relevant operation must be scoped to the authorized family and child.

Never rely on a user-supplied family identifier alone.

Prevent:

* Insecure direct object references.
* Cross-family data access.
* Unauthorized sibling access.
* Authorization bypass through API endpoints.
* Authorization bypass through HTMX requests.
* Cross-family attachment access.
* Cross-family notification delivery.

Use automated security tests covering these scenarios.

## 17. Security and privacy

### 17.1 Security requirements

Implement appropriate controls for:

* SQL injection.
* Cross-site scripting.
* Cross-site request forgery.
* Broken access control.
* Session fixation.
* Account takeover.
* Brute-force attacks.
* Invitation replay.
* Malicious file uploads.
* Server-side request forgery.
* Dependency vulnerabilities.
* Sensitive information exposure.

Use:

* Secure random identifiers.
* Parameterized database queries.
* Output escaping.
* Content Security Policy.
* HTTPS.
* Secure HTTP headers.
* Rate limiting.
* Request size limits.
* Appropriate request timeouts.
* Secure configuration handling.

Do not store credentials or private keys in the repository.

Do not expose sensitive internal errors to end users.

### 17.2 Child privacy

Apply strict data minimization.

Do not require:

* Exact birth date.
* Residential address.
* School information.
* Telephone number.
* Geographic location.
* Government-issued identity data.

Do not introduce third-party tracking.

Do not collect behavioural analytics about children for commercial purposes.

Do not expose private family information in public URLs, application logs, error reports or notifications.

### 17.3 Audit records

Record security-relevant and financial actions.

Include:

* Actor.
* Action.
* Target.
* Timestamp.
* Outcome.
* Relevant correlation identifier.

Audit membership changes, authentication events, financial actions, rule changes, request transitions and device revocations.

Do not store authentication secrets or unnecessary sensitive request payloads in audit logs.

### 17.4 Data ownership

Provide export functionality.

Support at least:

* CSV transaction export.
* Machine-readable JSON family data export.

Document data retention and deletion behavior.

Family deletion must be an explicit, authorized operation with clear warnings.

Financial immutability within an active family does not prohibit authorized deletion of an entire family's data.

Define how deletion interacts with audit records, backups and retained files.

Do not claim legal compliance or regulatory certification without independent validation.

Document relevant privacy considerations for operation in Switzerland and other jurisdictions.

## 18. Receipts and attachments

Support optional transaction receipt images.

Provide:

* Camera upload through supported browser functionality.
* Existing image upload.
* Receipt preview.
* Authorized receipt access.
* Receipt removal according to documented privacy rules.

Validate:

* File size.
* Actual content type.
* Supported image formats.
* Authorization.
* Storage location.

Remove unnecessary image metadata, particularly location metadata.

Use non-public attachment storage.

Define configurable storage limits.

Avoid exposing original uploaded filenames.

Do not implement external receipt OCR services or AI analysis during the beta.

## 19. Internationalization

Implement internationalization from the beginning.

Required beta languages:

* German, Switzerland: `de-CH`.
* English: `en`.

Use Swiss German written standard conventions:

* Use ä, ö and ü.
* Do not use ß.
* Use understandable Swiss financial terminology.

Preferred German labels:

* Sackgeld.
* Guthaben.
* Portemonnaie.
* Sparziel.
* Auszahlung.
* Einkauf.
* Gutschrift.
* Abbuchung.
* Verlauf.
* Frei verfügbar.
* Gesamtvermögen.

Default currency:
`CHF`

The domain model must include explicit currency information.

Support CHF throughout the beta.

Do not implement currency conversion, foreign exchange or mixed-currency balances during the beta.

Prepare the architecture for future currencies without introducing unnecessary complexity.

Do not hardcode translatable UI strings in application logic.

Localize:

* Amounts.
* Dates.
* Time.
* Number formats.
* Validation messages.
* Transaction types.
* Categories.
* Notifications.
* Accessibility labels.

## 20. Database and persistence

Design and document the relational data model.

Expected entities include:

* User.
* IdentityCredential.
* Session.
* Device.
* Invitation.
* Family.
* FamilyMembership.
* ChildProfile.
* ChildAccessAssignment.
* Account.
* LedgerTransaction.
* LedgerPosting.
* AllowanceRule.
* AllowanceRuleVersion.
* AllowanceOccurrence.
* SavingsGoal.
* SavingsAllocationRule.
* Wish.
* PaymentRequest.
* Reservation.
* Category.
* Notification.
* PushSubscription.
* Attachment.
* AuditEvent.
* OutboxEvent.

The actual schema may differ if justified through domain modelling.

Requirements:

* Primary keys.
* Foreign keys.
* Uniqueness constraints.
* Appropriate monetary constraints.
* Explicit tenant relationships.
* Appropriate indexes.
* Migration versioning.
* Atomic transactions.
* Safe concurrent operations.
* Deterministic financial calculations.
* Controlled deletion behavior.

Do not use soft deletion indiscriminately.

Do not implement account balances as independently mutable values without ledger consistency guarantees.

If balance projections are introduced, treat them as reproducible derived state.

Provide automated tests for database integrity constraints and migration behavior.

## 21. API design

Provide a documented, versioned HTTP API.

Preferred prefix:
`/api/v1`

The API should support future integration with native mobile clients.

Relevant resources include:

* Authentication.
* Families.
* Children.
* Accounts.
* Transactions.
* Allowance rules.
* Savings goals.
* Wishes.
* Payment requests.
* Categories.
* Analytics.
* Notifications.
* Devices.
* Attachments.

Define:

* Resource representations.
* Validation rules.
* Authorization requirements.
* Error responses.
* Pagination.
* Idempotency behavior.
* Concurrency semantics.
* Versioning strategy.

Provide an OpenAPI specification.

Ensure documented endpoints correspond to implemented functionality.

The server-rendered frontend and API must use shared application services.

Do not duplicate financial business logic.

## 22. Notification and background execution architecture

Implement reliable persistent background processing.

Expected responsibilities:

* Recurring allowance execution.
* Request expiration.
* Notification generation.
* Web Push delivery.
* Retry processing.
* Cleanup of expired invitations.
* Cleanup of temporary files.

Use a database-backed mechanism appropriate for the modular monolith.

Implement a transactional outbox or equivalent durable mechanism where required.

Financial transactions must not depend on successful notification delivery.

Notification failures must not roll back completed financial transactions.

Support:

* Retry policies.
* Bounded retries.
* Backoff.
* Failure observability.
* Duplicate suppression.
* Safe restart behavior.
* Graceful shutdown.

Avoid adding Redis, Kafka or RabbitMQ unless a genuine requirement demonstrates their necessity.

## 23. Repository structure

Establish a clean and maintainable repository structure.

Recommended baseline:

```
sackgeld/
├── README.md
├── README.de.md
├── AGENTS.md
├── LICENSE
├── SECURITY.md
├── CONTRIBUTING.md
├── CHANGELOG.md
├── Makefile
├── go.mod
├── go.sum
├── cmd/
│   ├── sackgeld/
│   └── sackgeld-admin/
├── internal/
│   ├── identity/
│   ├── family/
│   ├── authorization/
│   ├── accounts/
│   ├── ledger/
│   ├── allowance/
│   ├── cash/
│   ├── spending/
│   ├── savings/
│   ├── requests/
│   ├── categories/
│   ├── analytics/
│   ├── notifications/
│   ├── attachments/
│   ├── audit/
│   └── platform/
├── web/
│   ├── templates/
│   ├── static/
│   ├── css/
│   ├── js/
│   ├── icons/
│   └── locales/
├── migrations/
├── api/
├── tests/
│   ├── integration/
│   ├── e2e/
│   └── fixtures/
├── deploy/
├── docs/
│   ├── product/
│   ├── architecture/
│   ├── adr/
│   ├── design/
│   ├── planning/
│   ├── operations/
│   ├── user-guide/
│   └── prompts/
└── .github/
    └── workflows/
```

This is an architectural baseline, not a requirement to create unnecessary empty directories.

Adapt the structure when justified.

Keep repository source code and technical documentation predominantly in English.

Provide German user documentation and UI localization.

## 24. Documentation

Documentation is part of the product.

Create and maintain at least:

Product documentation

* Product vision.
* Product principles.
* Functional requirements.
* Non-functional requirements.
* Personas.
* User journeys.
* Feature catalogue.
* Beta scope.
* Glossary.

Architecture documentation

* System context.
* Container and component architecture.
* Domain model.
* Financial ledger.
* Database model.
* Authentication.
* Authorization.
* Tenant isolation.
* Security model.
* Scheduling.
* Background execution.
* Deployment architecture.
* Backup and restore.

Use Mermaid or another repository-renderable diagram format where appropriate.

Diagrams must correspond to the implemented architecture.

Design documentation

* Visual identity.
* Design system.
* Navigation.
* Screen inventory.
* User interaction patterns.
* Accessibility principles.

Operational documentation

* Installation.
* Configuration.
* Reverse proxy setup.
* HTTPS configuration.
* Passkey configuration.
* Backup.
* Restore.
* Upgrades.
* Troubleshooting.
* Security incident handling.

User documentation

* Getting started.
* Creating a family.
* Adding a child.
* Adding another parent.
* Installing the mobile application.
* Configuring pocket money.
* Managing cash.
* Recording purchases.
* Creating savings goals.
* Managing requests.

Keep documentation synchronized with implementation.

Store this master development mandate under:
`docs/prompts/sackgeld-beta-master-prompt.md`

## 25. Architecture Decision Records

Establish an ADR process.

ADR numbering:
`ADR-0001`, `ADR-0002`, etc.

Each ADR shall contain:

* Title.
* Status.
* Date.
* Context.
* Decision.
* Considered alternatives.
* Rationale.
* Consequences.
* Risks.
* Related decisions.

Create initial ADRs covering at least:

1. Product and architectural principles.
2. Go technology stack.
3. Progressive Web App.
4. Modular monolith.
5. PostgreSQL persistence.
6. Financial ledger.
7. Financial account model.
8. Transaction integrity and concurrency.
9. Family and authorization model.
10. Authentication and passkeys.
11. Recurring allowance processing.
12. Notification architecture.
13. Privacy and child data protection.
14. Internationalization.
15. Deployment and operations.
16. Testing strategy.
17. API design.
18. Offline behavior.
19. Attachment storage.

Accepted ADRs are binding until superseded by a documented decision.

Do not change architectural direction silently.

## 26. AGENTS.md

Create a root-level `AGENTS.md`.

It shall establish mandatory rules for all future coding agents and contributors.

Include:

* Product mission.
* Architecture.
* Domain boundaries.
* Financial invariants.
* Security requirements.
* Privacy requirements.
* Coding standards.
* Dependency policy.
* Testing requirements.
* Documentation requirements.
* ADR policy.
* Git workflow.
* Definition of Done.

Explicitly state:

Financial integrity must never be compromised.

No change may silently alter or delete committed monetary records.

No financial operation may bypass authorization.

No cross-family access is permitted.

No dependency may be introduced without a clear purpose.

No feature is complete without appropriate tests.

Do not disable failing tests merely to obtain a successful build.

Do not weaken security controls for convenience.

Update AGENTS.md when accepted architectural decisions require it.

## 27. Development program

Create the canonical development program under:
`docs/planning/development-program.md`

The program must track:

* Phase identifier.
* Objective.
* Requirements.
* Deliverables.
* Dependencies.
* Acceptance criteria.
* Implementation status.
* Evidence.
* Known limitations.

Use the following development phases.

### SG0 – Product Foundation

Deliver:

* Repository initialization.
* README.
* Product vision.
* Requirements.
* Architecture baseline.
* Initial ADRs.
* AGENTS.md.
* Development program.
* Initial CI configuration.
* Initial design system.

Acceptance:
The repository provides sufficient guidance for consistent implementation.

### SG1 – Family and Identity

Deliver:

* Initial family setup.
* Parent authentication.
* Passkeys.
* Recovery.
* Family memberships.
* Child profiles.
* Child onboarding.
* QR-code pairing.
* Device management.
* Authorization.
* Tenant isolation.

Acceptance:
A parent creates a family, registers a child, invites another parent and securely accesses the application from separate devices.

### SG2 – Financial Core

Deliver:

* Financial accounts.
* Ledger.
* Transactional postings.
* Balance calculation.
* Opening balances.
* Deposits.
* Reversals.
* Financial invariants.
* Concurrency controls.
* Administrative ledger verification.

Acceptance:
All monetary reference scenarios pass.
Concurrent transactions cannot produce incorrect or negative balances.

### SG3 – Pocket Money Automation

Deliver:

* Recurring rules.
* Weekly, biweekly and monthly schedules.
* Multiple contributing parents.
* Durable scheduler.
* Missed-payment recovery.
* Rule history.
* Next-payment calculation.
* Idempotency.

Acceptance:
Pocket money is credited correctly without requiring an active user session.
Restarting or retrying the scheduler does not create duplicate payments.

### SG4 – Cash and Spending

Deliver:

* Cash wallet.
* Cash payouts.
* Cash returns.
* Cash purchases.
* Parent-managed purchases.
* Cash gifts.
* Refunds.
* Categories.
* Receipt attachments.
* Cash reconciliation.
* Financial history.

Acceptance:
A complete pocket-money-to-cash-to-purchase lifecycle works correctly.

### SG5 – Savings

Deliver:

* Savings goals.
* Savings pots.
* Manual contributions.
* Automatic contributions.
* Savings forecasts.
* Savings calculator.
* Wish list.
* Goal purchases.
* Goal archiving.

Acceptance:
Savings allocations preserve total wealth and cannot generate additional money.
The child can manage and achieve multiple savings goals.

### SG6 – Family Interaction

Deliver:

* Payout requests.
* Purchase requests.
* Goal purchase requests.
* Approvals.
* Reservations.
* Rejection.
* Cancellation.
* Execution.
* Request expiry.
* In-app notifications.
* Web Push notifications.

Acceptance:
Multiple parents can safely interact with the same requests without duplicate financial execution.

### SG7 – Financial Insights

Deliver:

* Child financial dashboard.
* Parent overview.
* Transaction search.
* Filtering.
* Expense categories.
* Income analytics.
* Spending analytics.
* Savings analytics.
* Balance history.
* CSV export.
* JSON export.

Acceptance:
Analytics reconcile with the authoritative ledger.
Internal transfers are never counted as external income or consumption.

### SG8 – Mobile Experience

Deliver:

* Complete mobile-first experience.
* PWA manifest.
* Service Worker.
* Application icons.
* Installation guidance.
* Dark mode.
* Light mode.
* German localization.
* English localization.
* Accessibility improvements.
* Responsive desktop layouts.
* Offline fallback.

Acceptance:
The application is usable through supported mobile browsers and installable as a PWA.
Mobile-first design must already have been applied throughout earlier phases.
SG8 is the final mobile integration and refinement phase, not the first mobile implementation phase.

### SG9 – Production Readiness

Deliver:

* Production Docker image.
* Docker Compose deployment.
* Secure configuration.
* Database migrations.
* Backup and restore.
* Health endpoints.
* Operational logging.
* Security review.
* Dependency review.
* Complete integration testing.
* End-to-end testing.
* Operational documentation.

Acceptance:
A fresh installation can be deployed and operated using the provided documentation.
Backup and restore are successfully verified.

### SG10 – Beta Release

Deliver:

* Final regression testing.
* Beta acceptance report.
* Known limitations.
* Release notes.
* Version metadata.
* Deployment documentation.
* User documentation.
* Release artifacts.
* Beta release checklist.

Target:
`v0.1.0-beta.1`

Acceptance:
All mandatory beta requirements are fulfilled or explicitly identified as unresolved blockers.
Do not mark the beta release ready if mandatory requirements are incomplete.

## 28. Implementation workflow

Before modifying the repository:

1. Inspect the current repository state.
2. Identify existing files, branches and conventions.
3. Preserve existing work.
4. Identify applicable contributor instructions.
5. Initialize missing project foundations.
6. Establish the development program.
7. Create traceable implementation tasks.

If the repository is completely empty, perform the minimum initial bootstrap necessary to establish a default branch, provided repository permissions and the authorized workflow allow it.

Use feature branches and pull requests for subsequent work.

Do not rewrite existing history.

Do not force-push.

Do not merge pull requests unless explicitly authorized or permitted by an established repository policy.

Do not publish production releases, deploy public infrastructure or incur external costs without appropriate authorization.

For each development phase:

1. Review applicable requirements.
2. Review accepted ADRs.
3. Define implementation tasks.
4. Implement the functionality.
5. Implement automated tests.
6. Run relevant checks.
7. Update documentation.
8. Record acceptance evidence.
9. Review security implications.
10. Update the development program.

Maintain a continuously integrated, working application.

Prefer vertical slices that deliver demonstrable user value.

Do not postpone all user interface integration until the final development phase.

When a genuine blocker arises, document it, continue independent work where possible and clearly identify what remains unresolved.

## 29. Software engineering requirements

### 29.1 Go engineering

Follow idiomatic Go practices.

Use:

* Small, focused packages.
* Explicit error handling.
* Context propagation.
* Appropriate interfaces.
* Deterministic domain functions.
* Structured logging.
* Graceful shutdown.
* Explicit lifecycle management.

Avoid:

* Global mutable application state.
* Unnecessary interface hierarchies.
* Reflection-heavy frameworks.
* Excessive abstraction.
* Hidden side effects.
* Unbounded goroutine creation.
* Unbounded memory growth.
* Uncontrolled database transactions.

### 29.2 Dependency management

Prefer standard libraries and small, well-maintained dependencies.

Every significant dependency must have a documented purpose.

Check:

* Maintenance status.
* Security.
* Licensing.
* Transitive dependencies.
* Compatibility.

Avoid introducing dependencies for trivial functionality.

### 29.3 Performance

Optimize for the expected household and self-hosted workload.

Provide:

* Efficient database access.
* Appropriate indexes.
* Bounded transaction history queries.
* Responsive UI.
* Minimal frontend assets.
* Bounded background processing.

Test a representative workload including multiple concurrent family members.

Do not introduce distributed infrastructure for hypothetical future scale.

Document the supported single-application deployment model and known scaling boundaries.

Do not claim benchmark results that have not been measured.

## 30. Automated testing

Testing is mandatory.

### 30.1 Unit tests

Cover:

* Money calculations.
* Currency validation.
* Transaction classification.
* Ledger invariants.
* Savings allocation.
* Savings rounding.
* Savings forecasts.
* Request state transitions.
* Reservation calculations.
* Recurring schedule calculations.
* Authorization policies.

Use table-driven tests where appropriate.

### 30.2 Property and fuzz tests

Where beneficial, verify:

* Internal transfers preserve wealth.
* Every ledger transaction balances.
* Refunds do not exceed eligible amounts.
* Savings allocations never create money.
* Child asset accounts cannot become negative.
* Repeated operations with the same idempotency key do not create duplicates.
* Monetary calculations remain within allowed integer ranges.

### 30.3 Integration tests

Use a real PostgreSQL test database.

Cover:

* Database migrations.
* Transaction persistence.
* Concurrent withdrawals.
* Concurrent purchases.
* Concurrent request approvals.
* Concurrent request execution.
* Scheduler retries.
* Scheduler restart recovery.
* Missed occurrences.
* Family isolation.
* Membership revocation.
* Device revocation.
* Attachment access control.
* Ledger verification.
* Backup and restore.

Do not rely exclusively on mocked persistence for financial correctness.

### 30.4 Date and scheduling tests

Cover:

* Weekly schedules.
* Biweekly schedules.
* Monthly schedules.
* Month-end behavior.
* Leap years.
* Daylight saving time.
* Time zone conversion.
* Start dates.
* End dates.
* Paused rules.
* Modified rules.
* Missed executions.
* Restarts.

Inject a clock abstraction where needed for deterministic testing.

### 30.5 End-to-end tests

Automate at least the following scenario:

1. Create family.
2. Register parent.
3. Create child.
4. Onboard child device.
5. Invite second parent.
6. Configure recurring pocket money.
7. Execute scheduled payment.
8. View credited balance.
9. Request cash payout.
10. Approve request.
11. Execute payout.
12. Record cash purchase.
13. Create savings goal.
14. Transfer money into savings goal.
15. Record parent-managed purchase.
16. Record refund.
17. Review transaction history.
18. Review financial analytics.
19. Export financial data.

Test using independent authenticated sessions.

Include mobile viewport tests.

### 30.6 Security tests

Verify that:

* A child cannot credit their parent-managed account.
* A child cannot execute their own payout request.
* One child cannot access another child's information without authorization.
* One family cannot access another family's information.
* Revoked devices cannot access protected resources.
* Expired invitations cannot be used.
* Invitations cannot be replayed.
* CSRF protections work.
* Unauthorized API calls fail.
* Invalid file uploads are rejected.
* Financial actions cannot bypass authorization through alternate endpoints.

### 30.7 Test quality

Track coverage.

Target at least 90% meaningful coverage for critical financial domain logic where practical.

Do not use coverage percentages as a substitute for meaningful acceptance tests.

Critical financial and authorization invariants require explicit tests regardless of aggregate coverage.

Record actual test results.

Do not fabricate successful results.

## 31. Continuous integration

Create GitHub Actions workflows.

The CI pipeline shall include appropriate checks for:

* Go formatting.
* Go vet.
* Static analysis.
* Unit tests.
* Integration tests.
* Race detection.
* Security scanning.
* Dependency vulnerability scanning.
* Frontend checks.
* Database migrations.
* End-to-end tests.
* Docker image build.
* Documentation consistency.

Use `govulncheck` or an appropriately maintained equivalent for Go dependency vulnerability checks.

Pin GitHub Actions dependencies appropriately.

Do not expose deployment credentials to untrusted pull requests.

Prevent failed mandatory checks from being treated as successful.

Provide local commands equivalent to the primary CI checks.

## 32. Deployment

The application shall be deployable using Docker Compose.

A typical deployment consists of:

* Sackgeld application.
* PostgreSQL database.
* Optional supported reverse proxy.

Support configuration through environment variables and documented configuration files.

Provide:

* Production-oriented Dockerfile.
* Multi-stage build.
* Non-root application runtime.
* Appropriate container health checks.
* Persistent database volumes.
* Persistent attachment storage.
* Configuration example.
* Secret handling.
* HTTPS documentation.
* Graceful shutdown.

A new operator should be able to:

1. Clone the repository or obtain release artifacts.
2. Configure the environment.
3. Start the application and database.
4. Complete migrations safely.
5. Configure HTTPS.
6. Create the initial parent.
7. Begin using Sackgeld.

Provide a clear, minimal installation procedure.

Do not require paid cloud services.

## 33. Operations

### 33.1 Health and observability

Implement appropriate endpoints such as:

* `/healthz`
* `/readyz`

Expose operational state without leaking sensitive information.

Record relevant operational events:

* Application startup.
* Database connection.
* Scheduler failures.
* Background job failures.
* Notification failures.
* Migration errors.
* Financial invariant violations.

Use structured logs.

Do not log sensitive financial payloads, credentials or unnecessary child data.

If operational metrics are implemented, they must not require external tracking services.

### 33.2 Backup

Provide a documented backup mechanism covering:

* PostgreSQL data.
* Attachments.
* Required application configuration.
* Required cryptographic material and recovery considerations.

Explain how backups must be protected.

### 33.3 Restore

Provide documented restore procedures.

Test restoring into a fresh deployment.

Verify:

* Families.
* Authentication configuration.
* Financial balances.
* Transaction history.
* Savings goals.
* Pocket money rules.
* Attachments.
* Pending requests.
* Scheduled occurrences.

After restore, the scheduler must not duplicate previously committed payments.

### 33.4 Upgrades

Document:

* Application version upgrades.
* Database migrations.
* Backup before upgrade.
* Migration failure handling.
* Rollback limitations.
* Compatibility considerations.

Do not implement unsafe automatic database downgrades.

## 34. Demonstration environment

Provide optional fictional demonstration data.

The demo shall include:

* Two parents.
* At least two children.
* Different recurring pocket money rules.
* Several months of financial history.
* Cash balances.
* Multiple savings goals.
* Completed and pending requests.
* Expense categories.
* Refunds.
* Automatic savings contributions.

The demo should demonstrate the product without requiring extensive setup.

Never include real family information.

Never enable insecure demo credentials in a production installation.

Demo mode must be explicitly enabled and isolated.

Do not provide a public shared demo deployment containing actual user data.

## 35. Scope exclusions

The following features are explicitly outside the beta scope:

* Real bank account integration.
* Open Banking.
* Payment processing.
* Credit cards.
* Debit cards.
* TWINT integration.
* Cryptocurrency.
* Investments.
* Loans.
* Real interest payments.
* Foreign exchange.
* Native iOS application.
* Native Android application.
* Apple Watch application.
* External AI services.
* AI financial advice.
* Automated receipt OCR.
* Social media.
* Family chat.
* Advertising.
* Affiliate marketing.
* Commercial tracking.
* Subscription payments.
* Complex task or household chore management.
* Offline financial synchronization.
* Public family discovery.
* Financial settlements between parents.

Do not implement these features unless the product owner explicitly extends the scope.

Document promising future enhancements separately.

## 36. Mandatory beta acceptance criteria

The beta is ready only when the following criteria are fulfilled.

Product functionality

* A family can be created.
* Multiple parents can manage authorized children.
* Multiple children are supported.
* Children can securely access their own profiles.
* Pocket money can be credited automatically.
* Independent recurring rules are supported.
* Missed payments recover correctly.
* Duplicate payments are prevented.
* Parent-managed balances are correct.
* Cash wallets are correct.
* Cash payouts preserve total wealth.
* Cash purchases reduce total wealth correctly.
* Parent purchases reduce the correct balance.
* Refunds and corrections work correctly.
* Savings goals can be created.
* Manual savings contributions work.
* Automatic savings contributions work.
* Savings forecasts work.
* Savings simulations work.
* Wish lists work.
* Requests and approvals work.
* Reservations prevent conflicting spending.
* Requests cannot be executed twice.
* Transaction history is complete.
* Analytics reconcile with the ledger.
* Notifications work.
* Data exports work.

User experience

* The application has a consistent visual identity.
* The child dashboard is understandable.
* The parent dashboard is understandable.
* Mobile navigation works.
* Desktop navigation works.
* German localization is complete.
* English localization is complete.
* Light mode works.
* Dark mode works.
* PWA installation is supported.
* Offline behavior is understandable and safe.
* No mandatory screen contains placeholders.
* No visible beta action is nonfunctional.

Security

* Authentication is implemented.
* Account recovery is implemented.
* Child onboarding is secure.
* Sessions can be revoked.
* Devices can be revoked.
* Tenant isolation is verified.
* Authorization is verified.
* Financial concurrency is verified.
* Security tests pass.
* No known unresolved exploitable critical or high-severity vulnerability remains.
* Production deployment does not expose demo credentials.
* Privacy requirements are fulfilled.

Operations

* A production Docker image can be built.
* Docker Compose deployment works.
* Database migrations work.
* Health checks work.
* Backup works.
* Restore works.
* Upgrade documentation exists.
* Operational documentation is complete.
* User documentation is complete.
* CI checks pass.

Release

* All mandatory phases are completed.
* Accepted ADRs reflect the implementation.
* Development program contains acceptance evidence.
* Known limitations are documented.
* Release notes are complete.
* Version metadata is correct.
* Beta acceptance report is complete.

Any criteria that cannot be verified must remain explicitly unchecked.

Distinguish automated browser verification from physical-device verification.

If real iPhone or Android hardware is unavailable, document the remaining manual device acceptance tests.

Do not claim those tests have been executed.

## 37. Release artifacts

Prepare the following for the beta release:

* Source code.
* Version metadata.
* Docker image build configuration.
* Docker Compose configuration.
* Configuration templates.
* Database migrations.
* OpenAPI specification.
* Installation guide.
* User guide.
* Security documentation.
* Backup and restore guide.
* Release notes.
* Known limitations.
* Beta acceptance report.

Create:
`docs/planning/beta-readiness-report.md`

The report must contain:

* Product scope.
* Implemented features.
* Architecture overview.
* Development phase status.
* Test results.
* Financial integrity verification.
* Security verification.
* Deployment verification.
* Remaining limitations.
* Outstanding manual tests.
* Known risks.
* Release recommendation.

The release recommendation must be one of:

* GO.
* CONDITIONAL GO.
* NO GO.

Mandatory unresolved financial correctness or authorization issues require NO GO.

Unverified mandatory deployment functionality requires NO GO.

A CONDITIONAL GO must explicitly identify its release conditions.

## 38. Definition of Done

A feature is complete only when:

* The requirement is implemented.
* Domain behavior is correct.
* Authorization is enforced.
* Financial invariants are preserved.
* Error handling is appropriate.
* Automated tests exist.
* Relevant tests pass.
* The UI is integrated.
* Localization is available.
* Documentation is updated.
* Architectural decisions are respected.
* No unacceptable security regression is introduced.
* Acceptance evidence is recorded.

A successful compilation alone is not completion.

A mockup is not completion.

A placeholder implementation is not completion.

A passing unit test without required integration testing is not completion.

Documentation describing unimplemented functionality is not completion.

## 39. Final execution mandate

Begin by inspecting:
https://github.com/pblumer/sackgeld

Establish the product foundations and the SG0–SG10 development program.

Then execute the complete development program incrementally.

Prioritize:

1. Financial integrity.
2. Security and privacy.
3. Child usability.
4. Parent usability.
5. Maintainability.
6. Operational simplicity.
7. Visual quality.
8. Performance.

When requirements conflict, choose the solution that preserves security, financial correctness and data ownership.

Document material assumptions.

Do not introduce unnecessary complexity.

Do not stop after producing plans.

Do not leave essential features as future TODOs.

Do not silently reduce the product scope.

Continue implementation, testing and documentation until the beta acceptance criteria are satisfied or remaining blockers are explicitly documented.

The ultimate goal is a product that a parent can install, configure and use with their child in everyday life.

The child must be able to receive weekly pocket money, manage physical cash, understand spending, create savings goals and independently maintain an overview of their financial situation.

Build Sackgeld as a real product.

Not as a demonstration.

Not as a proof of concept.

Not as a disposable prototype.

Build a maintainable, secure and trustworthy foundation for its future development.

Target: Sackgeld v0.1.0-beta.1.
