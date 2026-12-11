package core

// notInAnArchivedAccount is an SQL condition on a row called conversations: its account still syncs.
const notInAnArchivedAccount = "conversations.account_id NOT IN (SELECT id FROM accounts WHERE archived_at IS NOT NULL)"

const secondsToUndoSend = 10
