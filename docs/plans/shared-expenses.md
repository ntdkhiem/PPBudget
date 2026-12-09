# Shared expenses on a transaction

Draft for discussion.

## Minimal implementation

1. Add **Someone owes me** beside **Notes** in the shared expense transaction dialog. Show a person and an amount owed. On **Save Changes**, append the agreement to the existing note. Cancel discards the draft.
2. When money arrives, use the existing **Paid by** control to link the repaid portion of the incoming transaction to the expense. Update the note manually to record the remaining amount.
3. Check the workflow from Transactions and Account history. Verify that existing notes survive, cancel discards edits, and each linked repayment reduces spending exactly once.

Reuse the existing notes field, transaction links, and save endpoint. Store the outstanding status in one boolean column on transactions.

## Proposed extension for multiple people

**Someone owes me** opens one row. **Add another person** adds a row with the same two fields. Allow removal of a draft row. Require a name and a positive amount for each row, and check the combined amount in cents against the expense before saving.

For a $90 dinner, enter Alex for $30 and Sam for $20. The combined amount owed is $50 and your share is $40. Save both entries in one pass as ordinary note text, for example `Alex owes $30.00. Sam owes $20.00.` Preserve any earlier note. After saving, edit the agreement directly in Notes.

If Alex pays $10, link $10 using **Paid by** and update the note to `Alex owes $20.00. Sam owes $20.00.` The link brings actual spending to $80. The note tracks each person's outstanding share manually. Validation covers the rows entered together, since earlier notes are free text.

## Finding outstanding shared expenses

Add `awaiting_reimbursement BOOLEAN NOT NULL DEFAULT FALSE` to transactions. Saving an owed entry sets the flag together with the note. Edits that omit the field preserve its value. Add an **Owed to me** shortcut on Transactions that requests flagged expenses across all dates through the existing paginated list endpoint. Apply the filter on the server before pagination. An expense appears once regardless of how many people owe money.

Keep the flag set after partial repayments. Once everyone has paid, **Mark as settled** clears the flag on save. Settlement is manual because the existing links record amounts against the expense as a whole. Verify that editing notes or linking one person's payment keeps an older expense discoverable, and that final settlement removes it from the filtered list while preserving its notes and payment links.

## Recommended decisions for the first version

- **Accounting.** Only an actual linked repayment changes effective spending. Flagging, settling, and reopening are tracking actions. For the $90 dinner, flagging leaves $90 of spending, linking $10 reduces it to $80, and marking it settled leaves it at $80. Check the bank balance and verify that the linked $10 is excluded from income.
- **Corrections.** Allow reopening from either transaction dialog without re-entering names, appending the note again, or creating a payment. A user can also settle a cash repayment or an amount they have forgiven. Recording any cash movement in the ledger is a separate action.
- **Pending imports.** Offer tracking on posted expenses, including manual entries. Show “Available once posted” for pending bank charges, since SimpleFIN can replace the pending transaction when it posts under a new ID.
- **List semantics.** Show matching purchases once each, scoped to the signed-in user. Any count refers to transactions. The purchase amount is the original charge. Per-person balances live in editable notes, so omit an aggregate amount owed. Reuse the existing transaction list and its pagination.
- **Acceptance check.** Use a prior-month dinner split between two people. Open it from account history, flag it, find it in Transactions, and link a partial payment. Settle it from the filtered list, then reopen it from account history. Verify the list refreshes after each save, that notes and links survive, and that retrying a save does not duplicate the split.
