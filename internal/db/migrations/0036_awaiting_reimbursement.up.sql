ALTER TABLE transactions ADD COLUMN awaiting_reimbursement BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT transactions_reimbursement_posted_expense
    CHECK (NOT awaiting_reimbursement OR (amount < 0 AND NOT is_pending));
