# Stage 2: clinical care

Status: the owner asked to proceed directly, so the decisions below were made during the design unless the main design already fixed them.

**Intent.** Complete the part of the journey between arrival and discharge: a doctor sees the patient, orders tests and medicines, and the lab, pharmacy and ward act on them live.

**Approach.** Extend the existing store, API and live topics. Separate services or a workflow engine would add moving parts and no benefit at this size.

| Area | Behaviour |
|---|---|
| Roles | Adds lab technician and pharmacist. Neither can open patient records; each sees only what their work needs. |
| Appointments | 15-minute slots, 09:00 to 17:00. The database refuses a double booking. Checking in issues an outpatient token that only the booked doctor can call. |
| Notes | Doctors write consultation notes (complaint, findings, diagnosis, plan); nurses write nursing notes. A saved note cannot be changed; a correction is a new note. |
| Prescriptions | One medicine each. A match with the patient's recorded allergies is refused unless the doctor gives a reason, which the pharmacist and nurse then see. The same medicine cannot be prescribed twice at once. |
| Pharmacy | Dispensing takes stock from the batch that expires first and never from an expired one. Low stock is flagged. |
| Medication schedule | Dispensing for an inpatient creates a dose for each ward round. A dose can be given from 60 minutes before it is due, is overdue 60 minutes after, and can be recorded once. Withholding needs a reason. Discharge or stopping cancels what is left. |
| Lab | Ordered, collected, resulted. Results are flagged against a reference range and reach the ordering doctor at once; critical ones appear as a banner until seen. |

**Limits.** Allergy matching compares words in free text, so it can miss a differently worded allergy. Reference ranges are examples for adults. No drug interaction or dose checks.

**Interface.** Both stages use one design system, recorded in `docs/design-system.md`.

**Tests.** Double booking, simultaneous dispensing of the last stock, one dose recorded twice, allergy override, expiry order, discharge cancelling doses, result flags, upgrade of a stage 1 database, and every route against all six roles.
