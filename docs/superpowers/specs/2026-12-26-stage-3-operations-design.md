# Stage 3: operations

Status: the owner asked to proceed directly, so the decisions below were made during the design unless the main design already fixed them.

**Intent.** Close the patient's journey (operation, discharge, bill) and give the hospital what it needs to plan and review its work.

**Approach.** Extend the existing store, API and live topics, as in stage 2. Charges are written in the same transaction as the care that causes them, so a bill cannot miss or repeat an item. The alternative, a clerk typing charges in, is how real bills go wrong.

| Area | Behaviour |
|---|---|
| Roles | Adds billing. It sees names, charges and invoices, never notes, results or allergies. |
| Theatres | A theatre, a surgeon and a patient can each be in one operation at a time; the database refuses an overlap. A surgeon's clinic appointments count too. Starting needs three safety checks: identity, site and consent. |
| Discharge | Needs a summary: diagnosis, treatment, instructions, follow-up. It is saved for good and can be printed. A patient in theatre or recovery cannot be discharged. |
| Charges | Consultations, emergency care, nights on a ward, medicines, lab tests and operations. A transfer is charged at each ward's own rate. A wrong charge can be removed, with a reason, until it is invoiced. |
| Invoices | Gather a patient's open charges once they have left the ward. Payments can never exceed the total. |
| Insurance | One policy per patient with a cover percentage. A claim is submitted, then approved or rejected, then paid. The claimed part cannot also be collected from the patient. |
| Prices | Set by an admin, so the person who sends bills does not set prices. |
| Shifts | One early, late or night shift per person per day, with at least 11 hours of rest between shifts. Shifts without a nurse or doctor are flagged. Everyone sees their own. |
| Reports | Up to 92 days: flow, waits, ward occupancy, theatres, lab speed and money. Exports to CSV. |

**Limits.** Claims are decided by a person in the app; no insurer is contacted. An issued invoice cannot be corrected or refunded. One currency, no tax. Prices are examples.

**Tests.** Overlapping operations, theatre in use, discharge during surgery, charges created once, ward nights across a transfer, simultaneous invoices and payments, claims, rest between shifts, report figures, upgrade from stage 2, and every route against all seven roles.
